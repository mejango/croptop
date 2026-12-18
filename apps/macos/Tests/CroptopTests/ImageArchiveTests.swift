import XCTest
import AppKit
import NaturalLanguage
@testable import Croptop

final class ImageArchiveTests: XCTestCase {
    private let fm = FileManager.default
    private let site = UUID().uuidString
    private let post = UUID().uuidString
    private let root = URL(fileURLWithPath: "/private/tmp").appendingPathComponent(UUID().uuidString)
    private var cache: URL { root.appendingPathComponent("cache") }
    private var images: URL { root.appendingPathComponent("sites/\(site)/Articles/\(post)") }

    override func setUpWithError() throws {
        try fm.createDirectory(at: images, withIntermediateDirectories: true)
    }

    override func tearDownWithError() throws {
        try fm.removeItem(at: root)
    }

    @MainActor
    func testTentativeTopicsStayOutOfAutomaticSearch() async throws {
        let file = images.appendingPathComponent("art.png")
        try screenshot().write(to: file)
        let archive = ImageArchive(root: root, cache: cache)
        let source = item(["art.png"])
        let first = try await archive.scan([source]) { _,_ in }
        let record = try XCTUnwrap(first.first)
        let target = cache.appendingPathComponent("vision2-" + record.digest)
        let empty = Data(#"{"text":"","labels":[]}"#.utf8)
        try empty.write(to: target)
        let restarted = ImageArchive(root: root, cache: cache)
        let next = try await restarted.scan([source]) { _,_ in }
        let saved = try XCTUnwrap(next.first)
        let guesses = await restarted.tentativeTopics(saved)
        XCTAssertTrue(saved.labels.isEmpty)
        XCTAssertTrue(guesses.count <= 4)
        XCTAssertEqual(try Data(contentsOf: target), empty)
        try Data([0]).write(to: file, options: .atomic)
        let stale = await restarted.tentativeTopics(saved)
        XCTAssertTrue(stale.isEmpty)
    }

    func testTopicReviewThresholds() {
        let scores: [(String, Float)] = [("fruit", 0.5), ("digital_art", 0.37), ("illustrations", 0.25), ("food", 0.09)]
        XCTAssertEqual(ImageArchive.topics(scores), ["fruit"])
        XCTAssertEqual(ImageArchive.topics(scores, tentative: true), ["digital art", "illustrations"])
    }

    func testIndexingDelay() {
        XCTAssertEqual(ImageArchive.delay(lowPower: false, thermal: .nominal), .zero)
        XCTAssertGreaterThan(ImageArchive.delay(lowPower: true, thermal: .nominal), .zero)
        XCTAssertGreaterThan(ImageArchive.delay(lowPower: false, thermal: .serious), .zero)
    }

    private func item(_ names: [String]) -> FeedItem {
        FeedItem(ipns: "peer", site: "test", postID: post, title: "No caption", summary: "", link: "", url: "",
                 created: 1, preview: false, pinned: false, siteID: site, attachments: names)
    }

    @MainActor
    private func screenshot() throws -> Data {
        let bitmap = try XCTUnwrap(NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: 1000, pixelsHigh: 240,
            bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
            bytesPerRow: 0, bitsPerPixel: 0))
        NSGraphicsContext.saveGraphicsState()
        defer { NSGraphicsContext.restoreGraphicsState() }
        NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
        NSColor.white.setFill()
        NSRect(x: 0, y: 0, width: 1000, height: 240).fill()
        NSString(string: "ORCHARD ARCHIVE").draw(at: NSPoint(x: 60, y: 65), withAttributes: [
            .foregroundColor: NSColor.black, .font: NSFont.boldSystemFont(ofSize: 78)
        ])
        return try XCTUnwrap(bitmap.representation(using: .png, properties: [:]))
    }

    @MainActor
    func testLateVisualTopicsPreserveVisionAndBlankEdits() async throws {
        let archive = ImageArchive(root: root, cache: cache)
        try screenshot().write(to: images.appendingPathComponent("photo.png"))
        var source = item(["photo.png"])
        let initial = try await archive.scan([source]) { _,_ in }
        let first = try XCTUnwrap(initial.first)
        let url = cache.appendingPathComponent("visual2-" + first.digest)
        try Data(#"{"labels":["orange","Orange"],"text":"fallback"}"#.utf8).write(to: url)
        source.imageSearchOverrides = ["photo.png": ImageSearchOverride(digest: first.digest, labels: [], text: "")]
        let updated = try await archive.scan([source]) { _,_ in }
        let edited = try XCTUnwrap(updated.first)
        XCTAssertTrue(edited.labels.isEmpty)
        XCTAssertTrue(edited.text.isEmpty)
        XCTAssertEqual(edited.automatic.labels, ["orange"] + first.labels)
        XCTAssertEqual(edited.automatic.text, first.text)
        try Data(#"{"labels":["fruit","automobile"]}"#.utf8).write(to: url)
        let changes = try await archive.visualChanges(updated)
        let merged = try XCTUnwrap(changes[0])
        XCTAssertEqual(merged.automatic.labels, ["fruit", "automobile"] + first.labels)
        XCTAssertTrue(merged.labels.isEmpty)
        XCTAssertTrue(merged.text.isEmpty)
        let unchanged = try await archive.visualChanges([merged])
        XCTAssertTrue(unchanged.isEmpty)
        let reset = try await archive.scan([item(["photo.png"])]) { _,_ in }
        XCTAssertEqual(reset.first?.labels, ["fruit", "automobile"] + first.labels)
        let multiple = await archive.matches(reset, topics: [:], query: PostQuery(scope: .owned, text: "automobile fruit"), useRelatedWords: false)
        XCTAssertEqual(multiple.first?.record.filename, "photo.png")
        let unrelated = await archive.matches(reset, topics: [:], query: PostQuery(scope: .owned, text: "car"), useRelatedWords: false)
        XCTAssertTrue(unrelated.isEmpty)
        _ = try await archive.scan([]) { _,_ in }
        XCTAssertTrue(fm.fileExists(atPath: url.path))
    }

    @MainActor
    func testLocalVisionCacheIsReusablePrivateAndPruned() async throws {
        let archive = ImageArchive(root: root, cache: cache)
        let screenshot = try screenshot()
        let file = images.appendingPathComponent("photo.png")
        try screenshot.write(to: file)
        try screenshot.write(to: images.appendingPathComponent("copy.png"))
        try Data([1,2,3]).write(to: images.appendingPathComponent("broken.png"))
        let source = item(["photo.png", "copy.png", "broken.png", "absent.jpg"])
        let partial = expectation(description: "First image is searchable before the scan finishes")
        let records = try await archive.scan([source], batch: { batch in
            if batch.first?.filename == "photo.png" {
                XCTAssertTrue(batch[0].text.uppercased().contains("ORCHARD"))
                partial.fulfill()
            }
        }) { _,_ in }
        await fulfillment(of: [partial], timeout: 1)
        XCTAssertEqual(records.map(\.filename), ["photo.png", "copy.png"])
        XCTAssertEqual(Set(records.map(\.digest)).count, 1)
        XCTAssertTrue(records.first?.text.uppercased().contains("ORCHARD") == true)
        XCTAssertFalse(try XCTUnwrap(records.first).labels.isEmpty)
        XCTAssertTrue(records.allSatisfy { $0.labels.count <= 4 })
        let topics = try await archive.classify(records, vocabulary: [site: ["Orchard"]])
        let found = await archive.matches(records, topics: topics, query: PostQuery(scope: .site(site), text: "orchard"))
        XCTAssertEqual(found.first?.kind, "Text in image")
        XCTAssertTrue(topics.values.first?.contains(where: { $0.name == "Orchard" }) == true)
        for excluded in [SearchScope.site("other"), .following] {
            let excludedHits = await archive.matches(records, topics: topics, query: PostQuery(scope: excluded, text: "orchard"))
            XCTAssertTrue(excludedHits.isEmpty)
        }
        let cached = try fm.contentsOfDirectory(at: cache, includingPropertiesForKeys: nil)
        XCTAssertEqual(cached.count, 1)
        let mode = try fm.attributesOfItem(atPath: cache.path)[.posixPermissions] as? Int
        XCTAssertEqual(mode, 0o700)
        let target = try XCTUnwrap(cached.first { $0.lastPathComponent.hasPrefix("vision2-") })
        let modified = try target.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate
        let restarted = ImageArchive(root: root, cache: cache)
        let results = try await restarted.scan([source]) { _,_ in }
        XCTAssertEqual(results.map(\.labels), records.map(\.labels))
        XCTAssertEqual(results.map(\.text), records.map(\.text))
        XCTAssertEqual(try target.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate, modified)
        var changed = source
        changed.title = "Revised title"
        let warm = try await restarted.scan([changed]) { _,_ in }
        XCTAssertEqual(warm.first?.item.title, changed.title)
        XCTAssertEqual(warm.first?.digest, records.first?.digest)
        // An edit belongs to one attachment even if two images share cache bytes.
        let correction = ImageSearchOverride(digest: records[0].digest, labels: ["mandarin"], text: "grove")
        changed.imageSearchOverrides = ["photo.png": correction]
        let edited = try await restarted.scan([changed]) { _,_ in }
        XCTAssertEqual(edited[0].text, "grove")
        XCTAssertEqual(edited[1].text, records[1].text)
        XCTAssertEqual(edited[0].automatic, records[0].automatic)
        let revised = try await restarted.classify(edited, vocabulary: [:])
        XCTAssertEqual(revised[edited[0].topicKey]?.first?.name, "mandarin")
        XCTAssertNotEqual(edited[0].topicKey, edited[1].topicKey)
        for term in ["mandarin", "grove"] {
            let hits = await restarted.matches(edited, topics: revised, query: PostQuery(scope: .site(site), text: term))
            XCTAssertEqual(hits.first?.record.filename, "photo.png")
        }
        let prior = await restarted.matches(edited, topics: revised, query: PostQuery(scope: .site(site), text: "orchard"))
        XCTAssertEqual(prior.map { $0.record.filename }, ["copy.png"])
        changed.imageSearchOverrides = ["photo.png": ImageSearchOverride(digest: "stale", labels: [], text: "stale")]
        let stale = try await restarted.scan([changed]) { _,_ in }
        XCTAssertEqual(stale[0].text, records[0].text)
        let reset = try await restarted.scan([source]) { _,_ in }
        XCTAssertEqual(reset[0].labels, records[0].labels)
        try Data([1]).write(to: file, options: .atomic)
        let current = await restarted.current(records)
        XCTAssertEqual(current.map(\.filename), ["copy.png"])
        _ = try await restarted.scan([]) { _,_ in }
        XCTAssertTrue(try fm.contentsOfDirectory(atPath: cache.path).isEmpty)
        try await restarted.clear()
        XCTAssertFalse(fm.fileExists(atPath: cache.path))
    }

    @MainActor
    func testRefusesEscapesAndFollowedContent() async throws {
        let archive = ImageArchive(root: root, cache: cache)
        let source = images.appendingPathComponent("source.png")
        try screenshot().write(to: source)
        try fm.createSymbolicLink(at: images.appendingPathComponent("link.png"), withDestinationURL: source)
        let alias = UUID().uuidString
        try fm.createSymbolicLink(at: images.deletingLastPathComponent().appendingPathComponent(alias),
                                  withDestinationURL: images)
        var linked = item(["source.png"])
        linked.postID = alias
        var followed = linked
        followed.siteID = nil
        followed.postID = post
        let records = try await archive.scan([item(["link.png", "./source.png", "../\(post)/source.png"]), linked, followed]) { _,_ in }
        XCTAssertTrue(records.isEmpty)
    }

    func testLocalEmbeddingAndLiteralFallback() async throws {
        let archive = ImageArchive(root: root, cache: cache)
        let labels: Set<String> = ["automobile", "night sky", "screen", "calculator"]
        let literal = await archive.relatedLabels("Night SKY", labels: labels)
        XCTAssertEqual(literal, ["night sky"])
        let missing = await archive.relatedLabels("z9q7", labels: labels)
        XCTAssertTrue(missing.isEmpty)
        guard NLEmbedding.wordEmbedding(for: .english) != nil else {
            throw XCTSkip("English word embedding unavailable on this Mac")
        }
        let related = await archive.relatedLabels("car", labels: labels)
        XCTAssertTrue(related.contains("automobile"))
        XCTAssertFalse(related.contains("calculator"))
    }

    func testClearDuringProgressInvalidatesScan() async throws {
        let archive = ImageArchive(root: root, cache: cache)
        do {
            _ = try await archive.scan([item(["missing.png"])]) { _,_ in try? await archive.clear() }
            XCTFail("Scan must stop after clear")
        } catch is CancellationError {}
        XCTAssertFalse(fm.fileExists(atPath: cache.path))
    }
}
