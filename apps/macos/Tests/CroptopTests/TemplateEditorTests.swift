import XCTest
@testable import Croptop

final class TemplateEditorTests: XCTestCase {
    private func template(_ json: String) throws -> SiteTemplate {
        try JSONDecoder().decode(SiteTemplate.self, from: Data(json.utf8))
    }

    func testBuiltInAndInstalledFilesAreReadOnly() throws {
        let standard = try template(#"{"source":"default","choice":{"forked":false},"editable":["template.json","assets/style.css"]}"#)
        XCTAssertEqual(standard.active, "")
        XCTAssertFalse(standard.canEdit)
        XCTAssertEqual(standard.initialFile(""), "assets/style.css")
        XCTAssertEqual(standard.initialFile("template.json"), "template.json")
        let installed = try template(#"{"source":"installed:bafy","choice":{"cid":"bafy","forked":false},"editable":["template.json"]}"#)
        XCTAssertEqual(installed.active, "bafy")
        XCTAssertFalse(installed.canEdit)
        XCTAssertEqual(installed.initialFile("assets/style.css"), "template.json")
    }

    func testOnlyAnAvailableForkCanBeEdited() throws {
        let missing = try template(#"{"source":"missing-fork","choice":{"forked":true},"editable":[]}"#)
        XCTAssertFalse(missing.canEdit)
        XCTAssertNil(missing.initialFile("template.json"))
        let fork = try template(#"{"source":"fork","choice":{"cid":"base","forked":true},"editable":["template.json"]}"#)
        XCTAssertTrue(fork.canEdit)
        XCTAssertEqual(fork.active, "base")
    }

    func testTemplateFileQueryRoundTripsReservedCharacters() throws {
        let path = "assets/a + b&c#d?é%.css"
        let query = API.templateQuery(path)
        XCTAssertFalse(query.contains("+"))
        let items = try XCTUnwrap(URLComponents(string: query)?.queryItems)
        XCTAssertEqual(items, [URLQueryItem(name: "path", value: path)])
    }
}
