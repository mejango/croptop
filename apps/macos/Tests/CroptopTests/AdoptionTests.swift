import XCTest
@testable import Croptop

final class AdoptionTests: XCTestCase {
    func testAdoptionKeepsWholeExportAndRejectsUnrelatedFiles() throws {
        let file = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: file) }
        try Data("age-encryption.org/v1".utf8).write(to: file)
        XCTAssertThrowsError(try API.adoptionBody(address: "site.eth", keyFile: file))

        let block = "-----BEGIN PRIVATE KEY-----\nfixture\n-----END PRIVATE KEY-----\n"
        let export = block + block
        try Data(export.utf8).write(to: file)
        let body = try API.adoptionBody(address: " site.eth\n", keyFile: file)
        XCTAssertEqual(body, ["name": "site.eth", "pem": export])
    }
}
