import XCTest
@testable import Croptop

final class SearchTests: XCTestCase {
    func testScopeTracksCurrentScreen() {
        XCTAssertEqual(SearchScope(screen: .feed), .following)
        XCTAssertEqual(SearchScope(screen: .ownedFeed), .owned)
        XCTAssertEqual(SearchScope(screen: .followingSite("ipns")), .followed("ipns"))
        XCTAssertEqual(SearchScope(screen: .site("id")), .site("id"))
        XCTAssertFalse(SearchScope.canOpen(from: .editor(site: "a", post: nil)))
        XCTAssertFalse(SearchScope.canOpen(from: .settings("a")))
    }

    func testQueryEncodesPhraseAndLiteralPlusWithoutChangingScope() throws {
        let text = "C++ \"lua 你好\"&scope=all#"
        let path = PostQuery(scope: .site("s"), text: text, offset: 50).path
        XCTAssertTrue(path.contains("C%2B%2B"))
        let parts = try XCTUnwrap(URLComponents(string: path))
        XCTAssertEqual(parts.path, "/v0/search")
        XCTAssertEqual(parts.queryItems?.filter { $0.name == "scope" }.map(\.value), ["owned"])
        XCTAssertEqual(parts.queryItems?.first { $0.name == "q" }?.value, text)
        XCTAssertEqual(parts.queryItems?.first { $0.name == "offset" }?.value, "50")
        XCTAssertEqual(parts.queryItems?.first { $0.name == "site" }?.value, "s")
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
        let parts = try XCTUnwrap(URLComponents(string: query.path))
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
