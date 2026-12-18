import SwiftUI

enum SearchScope: Hashable {
    case owned, following, all, site(String), followed(String)

    init(screen: Screen) {
        switch screen {
        case .site(let id): self = .site(id)
        case .followingSite(let ipns): self = .followed(ipns)
        case .ownedFeed: self = .owned
        default: self = .following
        }
    }

    var params: [URLQueryItem] {
        let scope: String
        switch self {
        case .site, .owned: scope = "owned"
        case .followed, .following: scope = "following"
        case .all: scope = "all"
        }
        var result = [URLQueryItem(name: "scope", value: scope)]
        switch self {
        case .site(let id), .followed(let id): result.append(URLQueryItem(name: "site", value: id))
        default: break
        }
        return result
    }
}

struct PostQuery: Hashable {
    var scope: SearchScope
    var text = ""
    var offset = 0
    var retry = 0
    var imageRevision = 0
    var asking = false

    private static func path(_ params: [URLQueryItem]) -> String {
        var url = URLComponents()
        url.path = "/v0/search"
        url.queryItems = params
        // Go decodes literal plus signs as spaces in form-style queries.
        return url.string!.replacingOccurrences(of: "+", with: "%2B")
    }

    func searchPath(visual: Bool) -> String {
        let semantic = visual && scope.includesOwned && !asking && !text.contains("\"")
        return Self.path(scope.params + [
            URLQueryItem(name: "q", value: text), URLQueryItem(name: "limit", value: "50"),
            URLQueryItem(name: "offset", value: String(offset))
        ] + (asking ? [URLQueryItem(name: "ask", value: "1")] : [])
          + (semantic ? [URLQueryItem(name: "visual", value: "1")] : []))
    }

    static func readerPath(_ item: FeedItem) -> String {
        let scope = item.siteID.map(SearchScope.site) ?? .followed(item.ipns)
        var params = scope.params + [URLQueryItem(name: "post", value: item.postID)]
        if let snapshot = item.snapshot { params.append(URLQueryItem(name: "snapshot", value: snapshot)) }
        return path(params)
    }
}

struct SearchPage: Decodable {
    var items: [FeedItem]
    var total: Int
    var incomplete: Bool
}

@MainActor
final class PageSearch: ObservableObject {
    @Published private(set) var expanded = false
    @Published var text = "" { didSet { if oldValue != text { reset() } } }
    @Published var asking = false { didSet { if oldValue != asking { reset() } } }
    @Published private(set) var hits: [FeedItem] = []
    @Published private(set) var loading = false
    @Published private(set) var checkingImages = false
    @Published private(set) var incomplete = false
    @Published private(set) var error: String?
    @Published private var revision = 0
    private var written: [FeedItem] = []
    private var images: [FeedItem] = []

    var term: String { text.trimmingCharacters(in: .whitespacesAndNewlines) }
    var active: Bool { expanded && !term.isEmpty }

    func open() { expanded = true }
    func close() {
        expanded = false
        text = ""
        asking = false
    }

    func reload() {
        if active { reset() }
    }

    private func reset() {
        revision += 1
        written = []
        images = []
        hits = []
        incomplete = false
        error = nil
        loading = active
        checkingImages = false
    }

    func query(_ scope: SearchScope, visualRevision: Int = 0) -> PostQuery {
        PostQuery(scope: scope, text: term, retry: revision,
                  imageRevision: !asking && scope.includesOwned ? visualRevision : 0, asking: asking)
    }

    // Preserve text ranking while using the matched attachment when both searches find a post.
    static func combine(_ posts: [FeedItem], _ images: [FeedItem]) -> [FeedItem] {
        let byID = Dictionary(images.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        var seen = Set<String>()
        var result = posts.compactMap { item -> FeedItem? in
            guard seen.insert(item.id).inserted else { return nil }
            if item.matchedImage != nil { return item }
            return byID[item.id] ?? item
        }
        result.append(contentsOf: images.filter { seen.insert($0.id).inserted })
        return result
    }

    func load(_ request: PostQuery, fetch: (PostQuery) async throws -> SearchPage) async {
        guard active else { return }
        loading = true
        do {
            var next = request
            var posts = [FeedItem]()
            var missing = false
            while true {
                try Task.checkCancellation()
                let page = try await fetch(next)
                guard !Task.isCancelled, request.retry == revision else { return }
                missing = missing || page.incomplete
                posts.append(contentsOf: page.items)
                next.offset += page.items.count
                if page.items.isEmpty || next.offset >= page.total { break }
            }
            written = posts
            incomplete = missing
            hits = Self.combine(written, images)
        } catch {
            guard !Task.isCancelled, request.retry == revision else { return }
            self.error = error.localizedDescription
        }
        loading = false
    }

    func loadImages(_ request: PostQuery, from archive: ImageSearch) async {
        guard active, !asking, request.scope.includesOwned else { return }
        checkingImages = true
        let extra = await archive.results(request)
        guard !Task.isCancelled, request.retry == revision else { return }
        checkingImages = false
        images = extra
        hits = Self.combine(written, images)
    }
}

struct PageSearchControls: View {
    private let controlSize: CGFloat = 28
    @ObservedObject var search: PageSearch
    let scope: SearchScope
    @ObservedObject var images: ImageSearch
    @FocusState private var focused: Bool
    @Environment(\.sitePalette) private var palette

    var body: some View {
        let request = search.query(scope, visualRevision: images.visualRevision)
        let imageQuery = PostQuery(scope: scope, text: request.text, retry: request.retry,
                                   imageRevision: images.revision, asking: request.asking)
        HStack(spacing: -1) {
            if search.expanded {
                HStack(spacing: 0) {
                    TextField(search.asking ? "Ask a question" : "Search posts", text: $search.text)
                        .textFieldStyle(.plain).font(Theme.body(15)).focused($focused)
                        .padding(.horizontal, 8).frame(minWidth: 90, idealWidth: 170, maxWidth: 220)
                        .onAppear { focused = true }
                        .onExitCommand { search.close() }
                        .onChange(of: search.term) { if $0.isEmpty { search.asking = false } }
                    Divider().frame(height: 18)
                    let action = search.asking ? "Switch to search" : "Ask about the posts on this page"
                    Button {
                        if search.active { search.asking.toggle() }
                        focused = true
                    } label: {
                        Image(systemName: "magnifyingglass")
                            .font(.system(size: 14))
                            .foregroundColor(search.asking ? .accentColor : palette.ink)
                            .frame(width: controlSize, height: controlSize)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.hover)
                    .accessibilityLabel(action)
                    .help(action)
                }
                .frame(height: controlSize)
                .overlay(Rectangle().strokeBorder(focused ? palette.ink : Theme.rule, lineWidth: 1).allowsHitTesting(false))
                .zIndex(1)
            }
            Button {
                if search.expanded { search.close() } else { search.open() }
            } label: {
                Image(systemName: search.expanded ? "xmark" : "magnifyingglass")
                    .font(.system(size: 14)).frame(width: controlSize, height: controlSize)
                    .overlay(Rectangle().strokeBorder(Theme.rule))
                    .contentShape(Rectangle())
            }
            .buttonStyle(.hover)
            .accessibilityLabel(search.expanded ? "Close search" : "Search posts")
            .help(search.expanded ? "Close search" : "Search posts (⌘F)")
            .keyboardShortcut("f", modifiers: .command)
        }
        .foregroundColor(palette.ink)
        .onChange(of: scope) { _ in search.close() }
        .task(id: request) {
            guard search.active else { return }
            do { try await Task.sleep(for: .milliseconds(180)) } catch { return }
            await search.load(request) { try await API.shared.search($0) }
        }
        .task(id: imageQuery) {
            guard search.active, !request.asking, scope.includesOwned else { return }
            do { try await Task.sleep(for: .milliseconds(180)) } catch { return }
            await search.loadImages(imageQuery, from: images)
        }
        .overlay(alignment: .topTrailing) {
            if search.expanded && !search.asking && scope.includesOwned && (!images.status.isEmpty || !images.visualStatus.isEmpty) {
                HStack {
                    if !images.visualStatus.isEmpty { Text(images.visualStatus) }
                    else {
                        Text(images.busy ? "Indexing \(images.status)" : images.status)
                        if !images.busy { Button("Retry") { images.refresh() } }
                    }
                }.font(Theme.body(12)).foregroundColor(Theme.muted).fixedSize().offset(y: -18)
            }
        }
    }
}

struct PageSearchStatus: View {
    @ObservedObject var search: PageSearch
    var visible: [FeedItem]? = nil

    var body: some View {
        let matches = visible ?? search.hits
        HStack {
            if let error = search.error {
                Text(error)
                Button("Retry") { search.reload() }
            } else if search.loading || (matches.isEmpty && search.checkingImages) {
                LoadingTicker()
            } else if matches.isEmpty {
                Text(search.asking ? "No supporting passage found." : "No matching posts.")
            } else {
                Text(matches.count == 1 ? "1 match" : "\(matches.count) matches")
                if search.asking && API.shared.isLocal {
                    SummarizePassages(question: search.term, sources: Array(matches.prefix(4)))
                        .id(search.term)
                }
            }
            if search.incomplete { Text("Some saved posts are unavailable.") }
        }.font(Theme.body(14)).foregroundColor(Theme.muted)
    }
}
