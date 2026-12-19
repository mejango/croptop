import SwiftUI
import XCTest
@testable import Croptop

final class ExtensionSettingsTests: XCTestCase {
    private let example = #"{"id":"news","name":"News","version":"1","slot":"above-feed","height":80,"html":"<p></p>","origins":["https://example.org"],"fields":[{"key":"headline","label":"Title","value":"Hi"}]}"#

    func testRetainedControlsFollowMovedRowsAndIgnoreRemoval() throws {
        let first = try SiteExtension.importing(Data(example.utf8), into: [])
        let other = try SiteExtension.importing(Data(example.replacingOccurrences(of: "news", with: "other").utf8), into: [])
        var packages = [first, other]
        let rows = Binding(get: { packages }, set: { packages = $0 })
        let row = rows.extensionRow(first, by: \.id)
        let text = row.fields.extensionRow(first.fields[0], by: \.key).value
        packages.swapAt(0, 1)
        text.wrappedValue = "Moved"
        XCTAssertEqual(packages[1].fields[0].value, "Moved")
        packages.removeLast()
        XCTAssertEqual(text.wrappedValue, "Hi")
        text.wrappedValue = "Late commit"
        row.wrappedValue.signInEnabled = true
        XCTAssertEqual(packages, [other])
        packages.removeAll()
        XCTAssertEqual(row.wrappedValue.id, first.id)
        text.wrappedValue = "Closed"
        XCTAssertTrue(packages.isEmpty)
    }

    func testExportCurrentSettingsAndImport() throws {
        var item = try SiteExtension.importing(Data(example.utf8), into: [])
        item.fields[0].value = "A new headline 🪴\nWelcome!"
        XCTAssertEqual(item.exportFilename, "news.croptop.json")
        XCTAssertEqual(try SiteExtension.importing(item.exportData(), into: []), item)
        item.fields[0].value = String(repeating: "x", count: SiteExtension.maxFileBytes)
        XCTAssertThrowsError(try item.exportData())
    }

    func testExportFilenameDoesNotUseUnsafeImportedPaths() throws {
        for id in ["../secret", "sub:file", ".hidden", "unsafe\n"] {
            let encoded = try JSONEncoder().encode(id)
            let json = example.replacingOccurrences(of: #""news""#, with: String(decoding: encoded, as: UTF8.self))
            let item = try SiteExtension.importing(Data(json.utf8), into: [])
            XCTAssertEqual(item.exportFilename, "extension.croptop.json")
        }
    }

    func testProviderMessageTypes() throws {
        var item = try SiteExtension.importing(Data(example.utf8), into: [])
        item.bridgeReviewType = "example.1:review_me"
        XCTAssertEqual(try SiteExtension.importing(item.exportData(), into: []), item)
        item.bridgeResultType = "x:" + String(repeating: "y", count: 126)
        XCTAssertEqual(try SiteExtension.importing(item.exportData(), into: []), item)
        for name in ["", "review", "a:b:c", "A:b", "a:_b", "a:b\n", "x:" + String(repeating: "y", count: 127)] {
            var invalid = item
            invalid.bridgeReviewType = name
            XCTAssertThrowsError(try SiteExtension.importing(invalid.exportData(), into: []))
            invalid = item
            invalid.bridgeResultType = name
            XCTAssertThrowsError(try SiteExtension.importing(invalid.exportData(), into: []))
        }
    }

    func testSignInApprovalStaysWithTheSite() throws {
        var item = try SiteExtension.importing(Data(example.utf8), into: [])
        item.signInOrigin = item.origins[0]
        item.signInPath = "/auth/start"
        item.identityEnabled = true
        XCTAssertThrowsError(try SiteExtension.importing(JSONEncoder().encode(item), into: []))
        item.signInEnabled = true
        XCTAssertNil(item.shareIdentity)
        item.shareIdentity = true
        let installed = try JSONEncoder().encode(item)
        XCTAssertThrowsError(try SiteExtension.importing(installed, into: []))
        XCTAssertEqual(try JSONDecoder().decode(SiteExtension.self, from: installed).signInEnabled, true)
        let imported = try SiteExtension.importing(item.exportData(), into: [])
        XCTAssertNil(imported.signInEnabled)
        XCTAssertNil(imported.identityEnabled)
        XCTAssertNil(imported.shareIdentity)
        var portable = imported
        portable.shareIdentity = true
        XCTAssertThrowsError(try SiteExtension.importing(JSONEncoder().encode(portable), into: []))
        XCTAssertEqual(try JSONDecoder().decode(SiteExtension.self, from: installed).shareIdentity, true)
        XCTAssertEqual(try JSONDecoder().decode(SiteExtension.self, from: installed).identityEnabled, true)
        item.signInEnabled = nil
        XCTAssertNil(item.identityEnabled)
        XCTAssertNil(item.shareIdentity)
        XCTAssertEqual(imported.signInOrigin, item.signInOrigin)
        XCTAssertEqual(imported.signInPath, "/auth/start")
        for path in ["//other.test", "/auth?next", "/auth#test", "/auth/../sign", "/auth%20here", ""] {
            var invalid = imported
            invalid.signInPath = path
            XCTAssertThrowsError(try SiteExtension.importing(invalid.exportData(), into: []))
        }
        item.signInOrigin = "https://other.example.org"
        XCTAssertThrowsError(try SiteExtension.importing(item.exportData(), into: []))
    }

    func testImportAndSettingsRoundTrip() throws {
        let item = try SiteExtension.importing(Data(example.utf8), into: [])
        var stored = item
        stored.storage = "local"
        XCTAssertEqual(try SiteExtension.importing(stored.exportData(), into: []), stored)
        stored.storage = "global"
        XCTAssertThrowsError(try SiteExtension.importing(stored.exportData(), into: []))
        XCTAssertThrowsError(try SiteExtension.importing(Data(example.utf8), into: [item]))
        XCTAssertThrowsError(try SiteExtension.importing(Data("{}".utf8), into: []))
        XCTAssertThrowsError(try SiteExtension.importing(Data(example.replacingOccurrences(of: "\"name\":", with: "\"extra\":1,\"name\":").utf8), into: []))
        var site = Site(id: "test", name: "Test", ipns: "key")
        XCTAssertNil(try site.extensionChange([]))
        site.croptopExtensions = [item]
        XCTAssertNil(try site.extensionChange([item]))
        XCTAssertEqual(try site.extensionChange([]) as? NSArray, [])
        var edited = item
        edited.fields[0].value = "New title"
        let other = try SiteExtension.importing(Data(example.replacingOccurrences(of: "news", with: "other").utf8), into: [item])
        site.croptopExtensions = [item, other]
        let changed = try XCTUnwrap(site.extensionChange([other, edited]))
        let data = try JSONSerialization.data(withJSONObject: changed)
        XCTAssertEqual(try JSONDecoder().decode([SiteExtension].self, from: data), [other, edited])
    }
}
