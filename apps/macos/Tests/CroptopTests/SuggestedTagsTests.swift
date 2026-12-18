import XCTest
@testable import Croptop

final class SuggestedTagsTests: XCTestCase {
    func testAvailableTagsExcludePostTagsAndSortByDisplayName() {
        let choices = ["a": "Zoom", "b": "Apple", "cat": ""]
        XCTAssertEqual(EditorTags.available(choices, excluding: []), ["b", "cat", "a"])
        XCTAssertEqual(EditorTags.available(choices, excluding: ["b", "new"]), ["cat", "a"])
        XCTAssertTrue(EditorTags.available(choices, excluding: Array(choices.keys)).isEmpty)
    }

    func testImageSearchEditsDistinguishClearResetAndRemoval() throws {
        let saved = ImageSearchOverride(digest: "abc", labels: ["fruit"], text: "orange")
        let original = ["photo.png": saved]
        var drafts = original.mapValues(ImageSearchDraft.init)
        XCTAssertNil(try ImageSearchDraft.field(drafts, original: original, removing: []))
        drafts["photo.png"]?.topics = " citrus, orange , "
        XCTAssertEqual(drafts["photo.png"]?.value.labels, ["citrus", "orange"])
        drafts["photo.png"]?.topics = ""
        drafts["photo.png"]?.text = ""
        let field = try XCTUnwrap(ImageSearchDraft.field(drafts, original: original, removing: []))
        let edits = try JSONDecoder().decode([String: ImageSearchOverride].self, from: Data(field.utf8))
        XCTAssertEqual(edits["photo.png"], ImageSearchOverride(digest: "abc", labels: [], text: ""))
        XCTAssertEqual(try ImageSearchDraft.field([:], original: original, removing: []), "{}")
        XCTAssertNil(try ImageSearchDraft.field(drafts, original: original, removing: ["photo.png"]))
    }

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
