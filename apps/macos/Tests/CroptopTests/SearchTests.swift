import SwiftUI
import XCTest
@testable import Croptop

final class SearchTests: XCTestCase {
    @MainActor
    func testPageSearchKeepsToolbarHeight() {
        _ = NSApplication.shared
        let search = PageSearch()
        let images = ImageSearch()
        func height() -> CGFloat {
            NSHostingView(rootView: PageSearchControls(search: search, scope: .site("site"), images: images)).fittingSize.height
        }
        let collapsed = height()
        XCTAssertGreaterThan(collapsed, 0)
        search.open()
        XCTAssertEqual(height(), collapsed)
        search.asking = true
        XCTAssertEqual(height(), collapsed)
        search.close()
        XCTAssertEqual(height(), collapsed)
    }

    func testScopeTracksCurrentScreen() {
        XCTAssertEqual(SearchScope(screen: .feed), .following)
        XCTAssertEqual(SearchScope(screen: .ownedFeed), .owned)
        XCTAssertEqual(SearchScope(screen: .followingSite("ipns")), .followed("ipns"))
        XCTAssertEqual(SearchScope(screen: .site("id")), .site("id"))
    }

    func testQueryEncodesPhraseAndLiteralPlusWithoutChangingScope() throws {
        let text = "C++ \"lua 你好\"&scope=all#"
        let path = PostQuery(scope: .site("s"), text: text, offset: 50).searchPath(visual: true)
        XCTAssertTrue(path.contains("C%2B%2B"))
        let parts = try XCTUnwrap(URLComponents(string: path))
        XCTAssertEqual(parts.path, "/v0/search")
        XCTAssertEqual(parts.queryItems?.filter { $0.name == "scope" }.map(\.value), ["owned"])
        XCTAssertEqual(parts.queryItems?.first { $0.name == "q" }?.value, text)
        XCTAssertEqual(parts.queryItems?.first { $0.name == "offset" }?.value, "50")
        XCTAssertEqual(parts.queryItems?.first { $0.name == "site" }?.value, "s")
    }

    func testVisualSearchIsLocalAndSkipsLiteralPhrasesAndAsk() {
        let term = PostQuery(scope: .site("s"), text: "orange glasses")
        XCTAssertTrue(term.searchPath(visual: true).contains("visual=1"))
        XCTAssertFalse(term.searchPath(visual: false).contains("visual=1"))
        for excluded in [PostQuery(scope: .following, text: "fruit"), PostQuery(scope: .owned, text: "fruit", asking: true),
                         PostQuery(scope: .owned, text: "\"fruit\"")] {
            XCTAssertFalse(excluded.searchPath(visual: true).contains("visual=1"))
        }
    }

    func testLazyReaderSelectsCorrectSourceForSamePost() throws {
        let json = #"{"total":1,"incomplete":true,"items":[{"ipns":"peer","site":"Name","id":"same","title":"","summary":"Found","match":"Body","link":"/","url":"","created":1,"preview":false,"pinned":false}]}"#
        let page = try JSONDecoder().decode(SearchPage.self, from: Data(json.utf8))
        XCTAssertTrue(page.incomplete)
        var item = try XCTUnwrap(page.items.first)
        XCTAssertNil(item.content)
        XCTAssertEqual(item.match, "Body")
        XCTAssertEqual(PostQuery.readerPath(item), "/v0/search?scope=following&site=peer&post=same")
        item.siteID = "mySite"
        XCTAssertEqual(PostQuery.readerPath(item), "/v0/search?scope=owned&site=mySite&post=same")
    }

    func testPrivateRecognitionScopes() {
        XCTAssertFalse(SearchScope.following.includesOwned)
        XCTAssertFalse(SearchScope.followed("k51").includesOwned)
        XCTAssertTrue(SearchScope.owned.includesOwned)
        XCTAssertTrue(SearchScope.site("my-site").includesOwned)
        XCTAssertTrue(SearchScope.all.includesOwned)
    }

    func testAskUsesSelectedScopeAndReopensOnlyCitedVersion() throws {
        let query = PostQuery(scope: .followed("peer"), text: "Where is the moon?", asking: true)
        let parts = try XCTUnwrap(URLComponents(string: query.searchPath(visual: true)))
        let fields = Dictionary(uniqueKeysWithValues: (parts.queryItems ?? []).map { ($0.name, $0.value ?? "") })
        XCTAssertEqual(fields["ask"], "1")
        XCTAssertEqual(fields["site"], "peer")
        XCTAssertEqual(fields["scope"], "following")
        var item = FeedItem(ipns: "peer", site: "Site", postID: "post", title: "", summary: "",
                            link: "", url: "", created: 0, preview: false, pinned: false)
        item.snapshot = "abc"
        XCTAssertTrue(PostQuery.readerPath(item).hasSuffix("&snapshot=abc"))
    }
}

extension SearchTests {
    private func post(_ id: String, hero: String? = nil) -> FeedItem {
        FeedItem(ipns: "peer", site: "Site", postID: id, title: id, summary: "", link: "", url: "",
                 created: 0, preview: false, pinned: false, hero: hero, siteID: "site")
    }

    @MainActor
    func testPageSearchPreservesRankAndUsesMatchingImageOnce() {
        let results = PageSearch.combine([post("a"), post("b", hero: "first.jpg")],
                                         [post("b", hero: "second.jpg"), post("c"), post("c")])
        XCTAssertEqual(results.map(\.postID), ["a", "b", "c"])
        XCTAssertEqual(results[1].hero, "second.jpg")
        var visual = post("b", hero: "first.jpg")
        visual.match = "Title"
        visual.visualMatch = true
        visual.attachments = ["first.jpg", "second.jpg"]
        XCTAssertEqual(PageSearch.combine([visual], [results[1]]).first?.matchedImage, "first.jpg")
    }

    @MainActor
    func testPageSearchFiltersBeyondFirstPageAndDropsStaleResults() async {
        let search = PageSearch()
        search.open()
        search.text = "  orange  "
        let scope = SearchScope.site("site")
        await search.load(search.query(scope)) { request in
            XCTAssertEqual(request.text, "orange")
            XCTAssertEqual(request.scope, scope)
            let items = request.offset == 0 ? [self.post("a"), self.post("b")] : [self.post("c")]
            return SearchPage(items: items, total: 3, incomplete: false)
        }
        XCTAssertEqual(search.hits.map(\.postID), ["a", "b", "c"])
        search.text = "new"
        XCTAssertTrue(search.hits.isEmpty)
        await search.load(search.query(scope)) { _ in
            search.close()
            return SearchPage(items: [self.post("late")], total: 1, incomplete: false)
        }
        XCTAssertFalse(search.active)
        XCTAssertFalse(search.loading)
        XCTAssertTrue(search.hits.isEmpty)
    }
}
