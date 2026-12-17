import SwiftUI

@MainActor
final class ImageSearch: ObservableObject {
    private let archive = ImageArchive()
    private let preference = "searchOwnedImageText"
    private var task: Task<Void, Never>?
    private var generation = 0
    @Published private(set) var enabled = UserDefaults.standard.bool(forKey: "searchOwnedImageText")
    @Published private(set) var paused = false
    @Published private(set) var busy = false
    @Published private(set) var status = ""
    @Published private(set) var revision = 0
    private var records: [ImageRecord] = []
    var local: Bool { API.shared.base.host == "127.0.0.1" || API.shared.base.host == "localhost" }

    func enable(_ value: Bool) {
        stop()
        enabled = value
        UserDefaults.standard.set(value, forKey: preference)
        paused = false
        records = []
        revision += 1
        status = ""
        if value { refresh() }
    }

    func pause() {
        stop()
        paused = true
    }

    private func stop() {
        generation += 1
        task?.cancel()
        busy = false
    }

    func clear() async {
        enable(false)
        do { try await archive.clear() }
        catch { status = "Couldn’t clear the image cache. Try again." }
    }

    func refresh() {
        guard local, enabled, !paused else { return }
        stop()
        busy = true
        let token = generation
        task = Task(priority: .utility) {
            do {
                try await Task.sleep(nanoseconds: 500_000_000)
                let items = try await API.shared.imagePosts()
                try Task.checkCancellation()
                let next = try await archive.scan(items) { [weak self] done, total in
                    await self?.report(done, total, token: token)
                }
                guard token == generation else { return }
                records = next
                revision += 1
                status = "\(next.count) images analyzed"
            } catch {
                guard token == generation else { return }
                status = "Image search incomplete. Try scanning again."
            }
            busy = false
        }
    }

    private func report(_ done: Int, _ total: Int, token: Int) {
        if token == generation { status = "\(done) of \(total) images" }
    }

    func resume() {
        paused = false
        refresh()
    }

    func results(_ query: PostQuery) async -> [FeedItem] {
        guard enabled, !records.isEmpty, query.scope.includesOwned, !query.text.isEmpty else { return [] }
        let token = generation
        let matches = await archive.matches(records, query: query)
        guard !matches.isEmpty, token == generation, let live = try? await API.shared.imagePosts(),
              token == generation else { return [] }
        let members = Dictionary(live.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        var seen = Set<String>()
        return matches.compactMap { record in
            guard var item = members[record.item.id], item.attachments?.contains(record.filename) == true,
                  seen.insert(item.id).inserted else { return nil }
            item.match = "Text in image"
            item.hero = record.filename
            item.summary = record.text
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

extension ImageArchive {
    func matches(_ records: [ImageRecord], query: PostQuery) -> [ImageRecord] {
        let terms = query.text.matches(of: #/\"[^\"]+\"|[^\s\"]+/#).map {
            String($0.output).trimmingCharacters(in: CharacterSet(charactersIn: "\""))
        }
        guard !terms.isEmpty else { return [] }
        return current(records.filter { record in
            if case .site(let id) = query.scope, id != record.item.siteID { return false }
            return terms.allSatisfy { record.text.localizedCaseInsensitiveContains($0) }
        })
    }
}

struct ImageSearchControls: View {
    @ObservedObject var images: ImageSearch
    @State private var settings = false

    var body: some View {
        Button { settings.toggle() } label: {
            Label("Images", systemImage: images.enabled ? "text.viewfinder" : "photo")
        }
        .buttonStyle(TextActionButtonStyle())
        .popover(isPresented: $settings) {
            VStack(alignment: .leading, spacing: 12) {
                Toggle("Search text in my images", isOn: Binding(get: { images.enabled }, set: images.enable))
                Text("Analyze images in your saved posts on this Mac. Recognized text stays in a local cache and is never published. Turning this off hides matches. Clear the cache to erase them.")
                    .fixedSize(horizontal: false, vertical: true)
                if !images.status.isEmpty { Text(images.status) }
                HStack {
                    if images.enabled {
                        if images.busy { Button("Pause") { images.pause() } }
                        else { Button(images.paused ? "Resume" : "Scan again") { images.resume() } }
                    }
                    Button("Clear cache") { Task { await images.clear() } }
                }
            }.frame(width: 320).padding()
        }
    }
}
