import Foundation
import CryptoKit
import Vision
import ImageIO

struct ImageRecord {
    let item: FeedItem
    let filename: String
    let text: String
    let digest: String
    fileprivate let stamp: ImageStamp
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
    private let root: URL
    private let cache: URL
    private var recent: [ImageStamp: ImageRecord] = [:]
    private var generation = UUID()

    init(root: URL = Node.dataDir,
         cache: URL = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask)[0]
            .appendingPathComponent("top.crop.croptop/ImageArchive")) {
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

    // Supply the complete owned feed. Canceled scans retain reusable work and never prune.
    func scan(_ items: [FeedItem], progress: @Sendable (Int, Int) async -> Void) async throws -> [ImageRecord] {
        let job = UUID()
        generation = job
        let fm = FileManager.default
        try fm.createDirectory(at: cache, withIntermediateDirectories: true, attributes: [.posixPermissions: 0o700])
        let images = items.filter { $0.siteID != nil }.flatMap { item in
            heroImageNames(item.attachments ?? []).map { (item, $0) }
        }
        var results: [ImageRecord] = []
        for (index, image) in images.enumerated() {
            await progress(index, images.count)
            try Task.checkCancellation()
            guard job == generation else { throw CancellationError() }
            if let record = try autoreleasepool(invoking: { try read(image.0, image.1) }) {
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

    private func cacheName(_ digest: String) -> String { "vision1-" + digest }

    private func read(_ item: FeedItem, _ name: String) throws -> ImageRecord? {
        guard let file = openImage(item, name) else { return nil }
        defer { try? file.close() }
        guard let stamp = ImageStamp(file) else { return nil }
        if let known = recent[stamp] {
            return ImageRecord(item: item, filename: name, text: known.text, digest: known.digest, stamp: stamp)
        }
        guard let data = try? file.read(upToCount: Int(stamp.size)),
              data.count == stamp.size, stamp == ImageStamp(file) else { return nil }
        let digest = SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
        let target = cache.appendingPathComponent(cacheName(digest))
        let text: String
        if let saved = try? String(contentsOf: target, encoding: .utf8) {
            text = saved
        } else {
            let free = try cache.resourceValues(forKeys: [.volumeAvailableCapacityKey]).volumeAvailableCapacity
            if let free, free < 128 * 1024 * 1024 { throw CocoaError(.fileWriteOutOfSpace) }
            guard let recognized = recognize(data) else { return nil }
            try Task.checkCancellation()
            text = recognized
            try text.write(to: target, atomically: true, encoding: .utf8)
        }
        return ImageRecord(item: item, filename: name, text: text, digest: digest, stamp: stamp)
    }

    private func recognize(_ data: Data) -> String? {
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
        let timeout = DispatchWorkItem { request.cancel() }
        DispatchQueue.global(qos: .utility).asyncAfter(deadline: .now() + 20, execute: timeout)
        defer { timeout.cancel() }
        do {
            try VNImageRequestHandler(cgImage: image).perform([request])
            return request.results?.compactMap { $0.topCandidates(1).first?.string }.joined(separator: "\n")
        } catch {
            return nil
        }
    }
}
