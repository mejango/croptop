import XCTest
@testable import Croptop

final class SuggestedTagsTests: XCTestCase {
    func testReviewUsesEditorTagRules() {
        XCTAssertFalse(SuggestedTags.valid("   ", tags: ""))
        XCTAssertFalse(SuggestedTags.valid("extra, tag", tags: ""))
        XCTAssertFalse(SuggestedTags.valid(" sun ", tags: "moon, sun"))
        XCTAssertTrue(SuggestedTags.valid("new tag", tags: "moon, sun"))
        XCTAssertEqual(EditorTags.adding(" sun, new tag, , new tag", to: "moon, sun"), "moon, sun, new tag")
    }

    func testDismissalIsScopedAndOpaque() {
        let key = SuggestedTags.key(site: "a", post: "1", suggestion: "digest-moon")
        XCTAssertFalse(key.contains("digest-moon"))
        XCTAssertEqual(key, SuggestedTags.key(site: "a", post: "1", suggestion: "digest-moon"))
        XCTAssertNotEqual(key, SuggestedTags.key(site: "b", post: "1", suggestion: "digest-moon"))
        XCTAssertNotEqual(key, SuggestedTags.key(site: "a", post: "2", suggestion: "digest-moon"))
        XCTAssertNotEqual(key, SuggestedTags.key(site: "a", post: "1", suggestion: "changed-moon"))
    }
}
