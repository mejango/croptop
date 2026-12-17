import Foundation
import CryptoKit
import CroptopMLDSA

enum SiteAuthorization: String {
    case session = "croptop-site-session-v1"
    case push = "croptop-site-push-v1"

    var signatureField: String { self == .session ? "signature" : "pushSignature" }
}

/// The stored representation uses the 32-byte seed. Expanded private keys are
/// temporary, and the C signing routine draws fresh coins via SecRandomCopyBytes.
struct SiteBinding: Sendable {
    let seed: Data
    let raw: Data

    private static func withKeys<T>(_ seed: Data, _ use: ([UInt8], [UInt8]) throws -> T) throws -> T {
        guard seed.count == 32 else { throw SigningValidationError.invalidKey }
        var publicKey = [UInt8](repeating: 0, count: 1952)
        var secretKey = [UInt8](repeating: 0, count: 4032)
        defer { secretKey.withUnsafeMutableBytes { _ = memset_s($0.baseAddress, $0.count, 0, $0.count) } }
        guard croptop_mldsa_keypair_internal(&publicKey, &secretKey, Array(seed)) == 0 else {
            throw SigningValidationError.invalidKey
        }
        return try use(publicKey, secretKey)
    }

    init(seed: Data, raw: Data, site: SiteIdentity) throws {
        self.seed = seed
        self.raw = raw
        do {
            var envelope = ProposalValidator.CBORReader(bytes: Array(raw))
            let count = try envelope.token(major: 5)
            guard count == 3 || count == 4, try envelope.token(major: 0) == 1 else { throw SigningValidationError.invalidKey }
            let body = try envelope.bytes(major: 2)
            guard try envelope.token(major: 0) == 2 else { throw SigningValidationError.invalidKey }
            let ed = try envelope.bytes(major: 2)
            guard try envelope.token(major: 0) == 3 else { throw SigningValidationError.invalidKey }
            let pq = try envelope.bytes(major: 2)
            // The host validates rotation against its pinned predecessor.
            if count == 4 {
                guard try envelope.token(major: 0) == 4, try envelope.bytes(major: 2).count == 3309 else {
                    throw SigningValidationError.invalidKey
                }
            }
            guard envelope.finished, ed.count == 64, pq.count == 3309 else { throw SigningValidationError.invalidKey }

            var fields = ProposalValidator.CBORReader(bytes: body)
            guard try fields.token(major: 5) == 6,
                  try fields.token(major: 0) == 1, try fields.token(major: 0) == 1,
                  try fields.token(major: 0) == 2, try fields.bytes(major: 2) == Array(site.cid),
                  try fields.token(major: 0) == 3, try fields.bytes(major: 3) == Array("ML-DSA-65".utf8),
                  try fields.token(major: 0) == 4 else { throw SigningValidationError.invalidKey }
            let expected = try fields.bytes(major: 2)
            guard try fields.token(major: 0) == 5, try fields.token(major: 0) > 0,
                  try fields.token(major: 0) == 6 else { throw SigningValidationError.invalidKey }
            let sequence = try fields.token(major: 0)
            guard fields.finished, sequence > 0, (sequence == 1) == (count == 3) else { throw SigningValidationError.invalidKey }

            let context = Array("croptop-site-binding-v1".utf8)
            let message = context + [0] + body
            let pub = try Curve25519.Signing.PublicKey(rawRepresentation: site.publicKey)
            guard pub.isValidSignature(Data(ed), for: Data(message)) else { throw SigningValidationError.invalidKey }
            try Self.withKeys(seed) { publicKey, _ in
                guard publicKey == expected, croptop_mldsa_verify(pq, message, message.count, context, context.count, publicKey) == 0 else {
                    throw SigningValidationError.invalidKey
                }
            }
        } catch { throw SigningValidationError.invalidKey }
    }

    func sign(_ authorization: Data, domain: SiteAuthorization) throws -> Data {
        let context = Array(domain.rawValue.utf8)
        let message = context + [0] + Array(authorization)
        return try Self.withKeys(seed) { _, secretKey in
            var signature = [UInt8](repeating: 0, count: 3309)
            guard croptop_mldsa_signature(&signature, message, message.count, context, context.count, secretKey) == 0 else {
                throw SigningValidationError.invalidKey
            }
            return Data(signature)
        }
    }
}
