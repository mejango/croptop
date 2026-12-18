import SwiftUI

struct VisualPage: Decodable {
    let status: String?
    let revision: Int
}

@MainActor
final class ImageSearch: ObservableObject {
    private let archive = ImageArchive()
    private var task: Task<Void, Never>?
    private var generation = 0
    @Published private(set) var busy = false
    @Published private(set) var status = ""
    @Published private(set) var revision = 0
    @Published private(set) var visualStatus = ""
    @Published private(set) var visualRevision = 0
    private var reportedWrites = 0
    private var hasVisualIndex = false
    private var vocabulary: [String: [String]] = [:]
    private var topics: [String: [TopicSuggestion]] = [:]
    private var records: [ImageRecord] = []
    private var completed = false
    var local: Bool { API.shared.isLocal }

    func monitorVisualIndex() async {
        guard local else { return }
        while !Task.isCancelled {
            if let page = try? await API.shared.visual() {
                let message = page.status ?? ""
                if visualStatus != message { visualStatus = message }
                if !hasVisualIndex {
                    hasVisualIndex = true
                    revision += 1
                }
                if !busy, page.revision != visualRevision {
                    await mergeVisualChanges(page.revision)
                }
            }
            try? await Task.sleep(for: .seconds(visualStatus.isEmpty && !busy ? 20 : 5))
        }
    }

    private func mergeVisualChanges(_ version: Int) async {
        let token = generation
        guard let changes = try? await archive.visualChanges(records),
              let inferred = try? await archive.classify(Array(changes.values), vocabulary: vocabulary),
              token == generation, !Task.isCancelled else { return }
        visualRevision = version
        guard !changes.isEmpty else { return }
        for (index, record) in changes { records[index] = record }
        topics.merge(inferred) { _, new in new }
        revision += 1
    }

    private func stop() {
        generation += 1
        task?.cancel()
        busy = false
    }

    func refresh(using tags: [String: [String]]? = nil) {
        if let tags { vocabulary = tags }
        guard local else { return }
        stop()
        busy = true
        status = ""
        let token = generation
        task = Task(priority: .utility) {
            do {
                try await Task.sleep(nanoseconds: 500_000_000)
                let items = try await API.shared.imagePosts()
                try Task.checkCancellation()
                // A site switch can interrupt the first scan. Rebuild its partial
                // results from cached images, keeping later full snapshots visible.
                if !completed {
                    records = []
                    topics = [:]
                }
                let next = try await archive.scan(items, batch: { [weak self] batch in
                    try await self?.append(batch, token: token)
                }) { [weak self] done, total in
                    await self?.report(done, total, token: token)
                }
                guard token == generation else { return }
                let classified = try await archive.classify(next, vocabulary: vocabulary)
                guard token == generation else { return }
                topics = classified
                completed = true
                records = next
                revision += 1
                status = ""
                let writes = await archive.writes
                if writes != reportedWrites, (try? await API.shared.visionChanged()) != nil {
                    reportedWrites = writes
                }
                guard token == generation else { return }
            } catch {
                guard token == generation else { return }
                status = "Image search incomplete."
            }
            busy = false
        }
    }

    private func report(_ done: Int, _ total: Int, token: Int) {
        if token == generation { status = "\(done) of \(total) images" }
    }

    private func append(_ batch: [ImageRecord], token: Int) async throws {
        guard !completed else { return }
        let classified = try await archive.classify(batch, vocabulary: vocabulary)
        guard generation == token else { return }
        topics.merge(classified) { _, new in new }
        records.append(contentsOf: batch)
        revision += 1
    }

    func indexedImages(site: String, post: String, filename: String? = nil) async -> [ImageRecord] {
        guard local else { return [] }
        return await archive.current(records.filter {
            $0.item.siteID == site && $0.item.postID == post && (filename == nil || $0.filename == filename)
        })
    }

    func tentativeTopics(_ record: ImageRecord) async -> [String] {
        await archive.tentativeTopics(record)
    }

    func suggestions(site: String, post: String) async -> [TopicSuggestion] {
        let selected = await indexedImages(site: site, post: post)
        var seen = Set<String>()
        return selected.flatMap { topics[$0.topicKey] ?? [] }
            .filter { seen.insert($0.name.lowercased()).inserted }
    }

    func results(_ query: PostQuery) async -> [FeedItem] {
        guard local, !records.isEmpty, query.scope.includesOwned, !query.text.isEmpty else { return [] }
        let token = generation
        let matches = await archive.matches(records, topics: topics, query: query, useRelatedWords: !hasVisualIndex)
        guard !matches.isEmpty, token == generation, let live = try? await API.shared.imagePosts(),
              token == generation else { return [] }
        let members = Dictionary(live.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        var seen = Set<String>()
        return matches.compactMap { match in
            let record = match.record
            guard var item = members[record.item.id], item.attachments?.contains(record.filename) == true,
                  seen.insert(item.id).inserted else { return nil }
            item.match = match.kind
            item.hero = record.filename
            item.summary = match.summary
            return item
        }
    }
}

extension SearchScope {
    var includesOwned: Bool {
        switch self {
        case .owned, .site, .all: return true
        default: return false
        }
    }
}
