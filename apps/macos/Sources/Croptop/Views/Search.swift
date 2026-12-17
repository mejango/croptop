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

    static func canOpen(from screen: Screen) -> Bool {
        switch screen {
        case .editor, .settings, .storageSettings: return false
        default: return true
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

    var path: String {
        Self.path(scope.params + [
            URLQueryItem(name: "q", value: text), URLQueryItem(name: "limit", value: "50"),
            URLQueryItem(name: "offset", value: String(offset))
        ] + (asking ? [URLQueryItem(name: "ask", value: "1")] : []))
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

struct SearchView: View {
    @EnvironmentObject private var model: AppModel
    @Environment(\.dismiss) private var dismiss
    @FocusState private var focused: Bool
    private let initial: SearchScope
    @State private var asking = false
    @State private var scope: SearchScope
    @State private var text = ""
    @State private var offset = 0
    @State private var page = SearchPage(items: [], total: 0, incomplete: false)
    @State private var loading = false
    @State private var error: String?
    @State private var opening: FeedItem?
    @State private var selected: FeedItem?
    @State private var retry = 0

    @ObservedObject var images: ImageSearch
    @State private var imageHits: [FeedItem] = []
    private var displayed: [FeedItem] {
        let shown = Set(page.items.map(\.id))
        return page.items + imageHits.filter { !shown.contains($0.id) }
    }

    init(screen: Screen, images: ImageSearch) {
        self.images = images
        initial = SearchScope(screen: screen)
        _scope = State(initialValue: initial)
    }

    private var query: PostQuery {
        PostQuery(scope: scope, text: text.trimmingCharacters(in: .whitespacesAndNewlines), offset: offset, retry: retry, asking: asking)
    }

    private var imageQuery: PostQuery {
        PostQuery(scope: scope, text: query.text, retry: retry, imageRevision: images.revision, asking: asking)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 14) {
                TextField(asking ? "Ask a question" : "Search posts", text: $text)
                    .font(Theme.body(18)).textFieldStyle(.plain).focused($focused)
                    .onChange(of: query.text) { _ in reset() }
                Picker("Search in", selection: $scope) {
                    switch initial {
                    case .site, .followed: Text("This site").tag(initial)
                    default: EmptyView()
                    }
                    Text("Your sites").tag(SearchScope.owned)
                    Text("Following").tag(SearchScope.following)
                    Text("Everything").tag(SearchScope.all)
                }
                .labelsHidden().fixedSize().onChange(of: scope) { _ in reset() }

                Button("Done") { dismiss() }.buttonStyle(TextActionButtonStyle()).keyboardShortcut(.cancelAction)
            }
            HStack(spacing: 14) {
                Picker("Mode", selection: $asking) {
                    Text("Search").tag(false)
                    Text("Ask").tag(true)
                }
                .labelsHidden().pickerStyle(.segmented).frame(width: 165)
                .onChange(of: asking) { _ in reset(); focused = true }
                Spacer()
                if asking, images.local, !loading, !page.items.isEmpty {
                    SummarizePassages(question: query.text, sources: Array(page.items.prefix(4)))
                        .id(query)
                } else if !asking && scope.includesOwned && !images.status.isEmpty {
                    Text(images.busy ? "Indexing \(images.status)" : images.status)
                        .font(Theme.body(13)).foregroundColor(Theme.muted)
                    if !images.busy { Button("Retry") { images.refresh() } }
                }
            }
            Divider()
            if let error {
                HStack {
                    Text(error)
                    Button("Retry") { reset(); retry += 1 }
                }
            } else if query.text.isEmpty {
                Text(asking ? "Ask about the text of saved posts to see quoted sources." : "Search titles, tags, text and images. Put a phrase in quotes to match it exactly.")
            } else if loading || opening != nil {
                LoadingTicker()
            } else {
                if page.incomplete { Text("Some saved posts are unavailable. Results may be incomplete.") }
                if page.total == 0 && imageHits.isEmpty {
                    Text(asking ? "No supporting passage found. Try different words or a wider scope." : "No matches. Try different words or a wider scope.")
                } else {
                    Text(asking ? "Passages from saved posts, ordered by relevance." : "\(displayed.count) shown" + (page.items.count < page.total ? " with more posts available" : ""))
                }
            }
            ScrollView {
                LazyVStack(alignment: .leading, spacing: 0) {
                    if !asking && query.text.isEmpty && !images.popular(scope).isEmpty {
                        Text("Suggested topics on this Mac").font(Theme.bold(16)).padding(.vertical, 10)
                        ForEach(images.popular(scope), id: \.self) { topic in
                            Button { text = topic } label: {
                                Label(topic, systemImage: "tag").padding(8)
                            }.buttonStyle(TextActionButtonStyle())
                        }
                    }
                    ForEach(Array(displayed.enumerated()), id: \.element.id) { index, item in
                        Button { opening = item } label: {
                            VStack(alignment: .leading, spacing: 5) {
                                HStack {
                                    if asking { Text("[\(index + 1)]").font(Theme.bold(14)) }
                                    Text(item.site).lineLimit(1)
                                    if item.siteID != nil { Text("Local copy") }
                                    Text(item.date.formatted(date: .abbreviated, time: .omitted))
                                    Spacer()
                                    Text(item.match ?? "")
                                }.font(Theme.body(13)).foregroundColor(Theme.muted)
                                Text(item.title.isEmpty ? "Untitled post" : item.title)
                                    .font(Theme.bold(18)).lineLimit(1)
                                Text(item.summary).font(Theme.body(15)).lineLimit(asking ? nil : 3)
                            }
                            .padding(12).frame(maxWidth: .infinity, alignment: .leading).contentShape(Rectangle())
                        }.buttonStyle(.hover).disabled(opening != nil)
                        Divider()
                    }
                    if !loading && !page.items.isEmpty && page.items.count < page.total {
                        Button("Load more") { offset = page.items.count }
                            .buttonStyle(TextActionButtonStyle()).padding(12)
                    }
                }
            }.id(PostQuery(scope: scope, text: query.text))
        }
        .font(Theme.body(14)).padding(Theme.content).frame(width: 680, height: 520).background(Theme.paper)
        .onAppear { focused = true }
        .task(id: imageQuery) { [imageQuery] in
            guard images.local, !asking, !imageQuery.text.isEmpty else { imageHits = []; return }
            try? await Task.sleep(for: .milliseconds(180))
            guard !Task.isCancelled else { return }
            let extra = await images.results(imageQuery)
            if !Task.isCancelled { imageHits = extra }
        }
        .task(id: query) { [query] in await load(query) }
        .task(id: opening) {
            guard let opening else { return }
            do {
                var item = try await API.shared.searchPost(opening)
                if imageHits.contains(where: { $0.id == opening.id && $0.match == opening.match }), let file = opening.hero, item.attachments?.contains(file) == true {
                    item.match = "Text in image"
                    item.hero = file
                }
                guard !Task.isCancelled else { return }
                selected = item
            } catch {
                guard !Task.isCancelled else { return }
                self.error = error.localizedDescription
            }
            self.opening = nil
        }
        .sheet(item: $selected) { item in FeedPostReader(item: item).environmentObject(model) }
        .onChange(of: model.screen) { _ in dismiss() }
    }

    private func reset() {
        imageHits = []
        loading = false
        opening = nil
        offset = 0
        page = SearchPage(items: [], total: 0, incomplete: false)
        error = nil
    }

    private func load(_ request: PostQuery) async {
        guard !request.text.isEmpty else { return }
        loading = true
        error = nil
        do {
            if request.offset == 0 { try await Task.sleep(nanoseconds: 180_000_000) }
            var next = try await API.shared.search(request)
            guard !Task.isCancelled, query == request else { return }
            if request.offset > 0 {
                let previous = Array(page.items.prefix(request.offset))
                let ids = Set(previous.map(\.id))
                next.items = previous + next.items.filter { !ids.contains($0.id) }
            }
            page = next
        } catch {
            guard !Task.isCancelled, query == request else { return }
            self.error = error.localizedDescription
        }
        loading = false
    }
}
