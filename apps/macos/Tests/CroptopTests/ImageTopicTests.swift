import XCTest
@testable import Croptop

final class ImageTopicTests: XCTestCase {
    func testRegistrationNeedsBothClues() {
        for text in ["noop.eth", "You are now the owner", "I am now the owner of a.ethical fund"] {
            XCTAssertTrue(TopicSuggestion.infer(text: text, labels: [], vocabulary: [], identity: "a").isEmpty)
        }
        let text = "You are now the owner\nof noop.eth"
        let topics = TopicSuggestion.infer(text: text, labels: ["document"], vocabulary: [], identity: "a")
        XCTAssertEqual(topics.map(\.name), ["ENS registration"])
        XCTAssertNotEqual(topics.first?.id, TopicSuggestion.infer(text: text, labels: [], vocabulary: [], identity: "b").first?.id)
    }

    func testPrivateSuggestionsPreferSiteTagsAndSkipNoise() {
        let topics = TopicSuggestion.infer(text: "Croptop and a category",
            labels: ["printed page", "cat", "structure", "croptop"], vocabulary: ["Croptop", "Cat", "other"], identity: "x")
        XCTAssertEqual(topics.map(\.name), ["Croptop", "cat"])
        XCTAssertTrue(topics.last?.evidence.contains("classifier") == true)
    }
}
