import XCTest
import CryptoKit
import CroptopMLDSA
@testable import CroptopMobileCore

final class SiteBindingTests: XCTestCase {
    private struct Fixture: Decodable {
        let name, pem: String
        let binding, msg, pushEd, pushMLDSA: Data

        static func load() throws -> Self {
            let root = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
                .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            let url = Bundle(for: SiteBindingTests.self).url(forResource: "site-identity-v1", withExtension: "json")
                ?? root.appendingPathComponent("testdata/site-identity-v1.json")
            return try JSONDecoder().decode(Self.self, from: Data(contentsOf: url))
        }
    }

    func testGoBackupAndBothAuthorizationDomains() throws {
        let f = try Fixture.load()
        let imported = try SiteIdentity(pem: f.pem)
        let identity = try SiteIdentity(keychainData: imported.keychainData)
        XCTAssertEqual(identity.ipns, f.name)
        var pk = [UInt8](repeating: 0, count: 1952)
        var sk = [UInt8](repeating: 0, count: 4032)
        XCTAssertEqual(croptop_mldsa_keypair_internal(&pk, &sk, Array(identity.keychainData[33..<65])), 0)

        let wrapped = Data("croptop-site-auth-v1\0".utf8) + Data(SHA256.hash(data: f.binding)) + f.msg
        let ed = try Curve25519.Signing.PublicKey(rawRepresentation: identity.publicKey)
        XCTAssertTrue(ed.isValidSignature(f.pushEd, for: wrapped))
        for domain in [SiteAuthorization.session, .push] {
            let auth = try identity.authorization(f.msg, domain: domain)
            XCTAssertEqual(auth["binding"], f.binding.base64EncodedString())
            let signature = try XCTUnwrap(Data(base64Encoded: try XCTUnwrap(auth[domain.signatureField])))
            XCTAssertTrue(ed.isValidSignature(signature, for: wrapped))
            XCTAssertFalse(ed.isValidSignature(signature, for: f.msg))
            let context = Array(domain.rawValue.utf8)
            let message = context + [0] + Array(wrapped)
            let sig = try XCTUnwrap(Data(base64Encoded: try XCTUnwrap(auth["sig_mldsa"])))
            XCTAssertEqual(sig.count, 3309)
            guard sig.count == 3309, f.pushMLDSA.count == 3309 else { return XCTFail() }
            XCTAssertEqual(croptop_mldsa_verify(Array(sig), message, message.count, context, context.count, pk), 0)
            let valid = croptop_mldsa_verify(Array(f.pushMLDSA), message, message.count, context, context.count, pk) == 0
            XCTAssertEqual(valid, domain == .push)
        }
    }

    func testRejectIncompleteOrMismatchedKeys() throws {
        let f = try Fixture.load()
        let bytes = try SiteIdentity(pem: f.pem).keychainData
        for index in [0, 1, 33, 65, bytes.count - 1] {
            var changed = bytes
            changed[index] ^= 1
            XCTAssertThrowsError(try SiteIdentity(keychainData: changed))
        }
        XCTAssertThrowsError(try SiteIdentity(pem: f.pem.components(separatedBy: "-----BEGIN CROPTOP BINDING")[0]))
        XCTAssertThrowsError(try SiteIdentity(pem: f.pem + "junk"))
        XCTAssertThrowsError(try SiteIdentity(pem: f.pem + String(repeating: " ", count: SiteIdentity.maximumPEMBytes)))
        let legacy = try SiteIdentity(keychainData: Data(bytes[1..<33]))
        let fields = try legacy.authorization(f.msg, domain: .session)
        XCTAssertEqual(fields.count, 1)
        let signature = try XCTUnwrap(Data(base64Encoded: try XCTUnwrap(fields["signature"])))
        let ed = try Curve25519.Signing.PublicKey(rawRepresentation: legacy.publicKey)
        XCTAssertTrue(ed.isValidSignature(signature, for: f.msg))
    }
}
