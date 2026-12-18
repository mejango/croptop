import Foundation
import CryptoKit
import Vision
import ImageIO
import NaturalLanguage

struct ImageRecord {
    let item: FeedItem
    let filename: String
    let automatic: ImageSearchOverride
    fileprivate let stamp: ImageStamp

    var digest: String { automatic.digest }
    var topicKey: String { item.id + "/" + digest + "/" + filename }
    private var effective: ImageSearchOverride {
        guard let edit = item.imageSearchOverrides?[filename], edit.digest == digest else { return automatic }
        return edit
    }
    var text: String { effective.text }
    var labels: [String] { effective.labels }
}

private struct ImageAnalysis: Codable {
    let text: String
    let labels: [String]
}

private struct ImageStamp: Hashable {
    let device: dev_t
    let inode: ino_t
    let size: Int64
    let seconds: Int
    let nanos: Int

    init?(_ handle: FileHandle) {
        var info = stat()
        guard fstat(handle.fileDescriptor, &info) == 0,
              info.st_mode & S_IFMT == S_IFREG, info.st_size > 0, info.st_size <= 32 * 1024 * 1024 else { return nil }
        device = info.st_dev
        inode = info.st_ino
        size = info.st_size
        seconds = info.st_ctimespec.tv_sec
        nanos = info.st_ctimespec.tv_nsec
    }
}

actor ImageArchive {
    private lazy var english = NLEmbedding.wordEmbedding(for: .english)

    func relatedLabels(_ query: String, labels: Set<String>) -> Set<String> {
        let word = query.lowercased().trimmingCharacters(in: .whitespacesAndNewlines)
        guard !word.isEmpty else { return [] }
        var result = labels.filter { $0.localizedCaseInsensitiveContains(word) }
        guard (3...48).contains(word.count), word.allSatisfy(\.isLetter),
              let english, english.contains(word) else { return result }
        for label in labels where !result.contains(label) {
            if Task.isCancelled { break }
            let other = label.lowercased()
            if english.contains(other), english.distance(between: word, and: other) <= 0.90 {
                result.insert(label)
            }
        }
        return result
    }

    private let root: URL
    private let cache: URL
    private var recent: [ImageStamp: ImageRecord] = [:]
    private var generation = UUID()

    static let cacheDirectory = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0]
        .appendingPathComponent("top.crop.croptop/ImageArchive")

    init(root: URL = Node.dataDir, cache: URL = ImageArchive.cacheDirectory) {
        self.root = root
        self.cache = cache
    }

    func clear() throws {
        generation = UUID()
        recent.removeAll()
        if FileManager.default.fileExists(atPath: cache.path) {
            try FileManager.default.removeItem(at: cache)
        }
    }

    private func openImage(_ item: FeedItem, _ name: String) -> FileHandle? {
        guard let site = item.siteID, UUID(uuidString: site) != nil, UUID(uuidString: item.postID) != nil,
              !name.contains("/"), !name.contains("\0"), mediaKind(name) == "image" else { return nil }
        let url = root.appendingPathComponent("sites/\(site)/Articles/\(item.postID)").appendingPathComponent(name)
        // Disallow links in every component, even if the attachment changed during a scan.
        let fd = open(url.path, O_RDONLY | O_NOFOLLOW_ANY | O_NONBLOCK | O_CLOEXEC)
        return fd < 0 ? nil : FileHandle(fileDescriptor: fd, closeOnDealloc: true)
    }

    func current(_ records: [ImageRecord]) -> [ImageRecord] {
        records.filter { record in
            guard let file = openImage(record.item, record.filename) else { return false }
            defer { try? file.close() }
            return ImageStamp(file) == record.stamp
        }
    }

    static func delay(lowPower: Bool, thermal: ProcessInfo.ThermalState) -> Duration {
        if thermal == .critical { return .seconds(10) }
        return lowPower || thermal == .serious ? .seconds(1) : .zero
    }

    // Supply the complete owned feed. Canceled scans retain reusable work and never prune.
    func scan(_ items: [FeedItem],
              batch: @Sendable ([ImageRecord]) async throws -> Void = { _ in },
              progress: @Sendable (Int, Int) async -> Void) async throws -> [ImageRecord] {
        let job = UUID()
        generation = job
        let fm = FileManager.default
        try fm.createDirectory(at: cache, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        try Task.checkCancellation()
        let images = items.filter { $0.siteID != nil }.flatMap { item in
            heroImageNames(item.attachments ?? []).map { (item, $0) }
        }
        var results: [ImageRecord] = []
        var sent = 0
        var last = ContinuousClock.now
        var analyzed = false
        for (index, image) in images.enumerated() {
            if index == 0 || last.duration(to: .now) >= .seconds(1) || (sent == 0 && !results.isEmpty) {
                await progress(index, images.count)
                if sent < results.count {
                    try await batch(Array(results[sent...]))
                    sent = results.count
                }
                last = .now
            }
            if analyzed {
                analyzed = false
                let process = ProcessInfo.processInfo
                let delay = Self.delay(lowPower: process.isLowPowerModeEnabled, thermal: process.thermalState)
                if delay > .zero { try await Task.sleep(for: delay) }
            }
            try Task.checkCancellation()
            guard job == generation else { throw CancellationError() }
            if let record = try autoreleasepool(invoking: { try read(image.0, image.1, analyzed: &analyzed) }) {
                results.append(record)
            }
        }
        try Task.checkCancellation()
        let live = Set(results.map { cacheName($0.digest) })
        for name in try fm.contentsOfDirectory(atPath: cache.path) where !live.contains(name) {
            try fm.removeItem(at: cache.appendingPathComponent(name))
        }
        await progress(images.count, images.count)
        try Task.checkCancellation()
        guard job == generation else { throw CancellationError() }
        let valid = current(results)
        recent = Dictionary(valid.map { ($0.stamp, $0) }, uniquingKeysWith: { first, _ in first })
        return valid
    }

    private func cacheName(_ digest: String) -> String { "vision2-" + digest }

    private func read(_ item: FeedItem, _ name: String, analyzed: inout Bool) throws -> ImageRecord? {
        guard let file = openImage(item, name) else { return nil }
        defer { try? file.close() }
        guard let stamp = ImageStamp(file) else { return nil }
        if let known = recent[stamp] {
            return ImageRecord(item: item, filename: name, automatic: known.automatic, stamp: stamp)
        }
        guard let data = try? file.read(upToCount: Int(stamp.size)),
              data.count == stamp.size, stamp == ImageStamp(file) else { return nil }
        let digest = SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
        let target = cache.appendingPathComponent(cacheName(digest))
        let analysis: ImageAnalysis
        if let bytes = try? Data(contentsOf: target),
           let saved = try? JSONDecoder().decode(ImageAnalysis.self, from: bytes) {
            analysis = saved
        } else {
            let free = try cache.resourceValues(forKeys: [.volumeAvailableCapacityKey]).volumeAvailableCapacity
            if let free, free < 128 * 1024 * 1024 { throw CocoaError(.fileWriteOutOfSpace) }
            analyzed = true
            guard let recognized = recognize(data) else { return nil }
            try Task.checkCancellation()
            analysis = recognized
            try JSONEncoder().encode(analysis).write(to: target, options: .atomic)
        }
        return ImageRecord(item: item, filename: name, automatic: ImageSearchOverride(
            digest: digest, labels: analysis.labels, text: analysis.text), stamp: stamp)
    }

    private func recognize(_ data: Data) -> ImageAnalysis? {
        guard let source = CGImageSourceCreateWithData(data as CFData, nil),
              let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
              let width = properties[kCGImagePropertyPixelWidth] as? Int,
              let height = properties[kCGImagePropertyPixelHeight] as? Int,
              width > 0, height > 0, width <= 80_000_000 / height else { return nil }
        let options: [CFString: Any] = [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: 2560
        ]
        guard let image = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary) else { return nil }
        let request = VNRecognizeTextRequest()
        request.automaticallyDetectsLanguage = true
        let classifier = VNClassifyImageRequest()
        let handler = VNImageRequestHandler(cgImage: image)
        // Perform independently so a failure in one framework request preserves the other result.
        try? perform(request, with: handler)
        guard !Task.isCancelled else { return nil }
        try? perform(classifier, with: handler)
        guard request.results != nil || classifier.results != nil else { return nil }
        let words = request.results?.compactMap { $0.topCandidates(1).first?.string } ?? []
        let labels = (classifier.results ?? []).filter { $0.confidence >= 0.5 }.prefix(4).map {
            $0.identifier.lowercased().replacingOccurrences(of: "_", with: " ")
        }
        return ImageAnalysis(text: words.joined(separator: "\n"), labels: labels)
    }

    private func perform(_ request: VNRequest, with handler: VNImageRequestHandler) throws {
        let timeout = DispatchWorkItem { request.cancel() }
        DispatchQueue.global(qos: .utility).asyncAfter(deadline: .now() + 20, execute: timeout)
        defer { timeout.cancel() }
        try handler.perform([request])
    }
}
