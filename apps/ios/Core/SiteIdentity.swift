import CryptoKit
import Foundation

public enum SigningValidationError: Error, LocalizedError, Equatable {
    case invalidKey
    case invalidOrigin
    case invalidChallenge
    case invalidProposal(String)

    public var errorDescription: String? {
        switch self {
        case .invalidKey: return "Choose a complete, unencrypted Croptop site key backup in PEM format."
        case .invalidOrigin: return "Connect using a secure Croptop service address."
        case .invalidChallenge: return "The connection request could not be verified. Try connecting again."
        case .invalidProposal(let reason): return "The publication could not be verified: \(reason). Your draft is still saved."
        }
    }
}

/// Imported seed material belongs in the platform
/// keychain; neither this seed nor the original PEM belongs in API requests.
public struct SiteIdentity: Sendable {
    private let key: Curve25519.Signing.PrivateKey

    private var binding: SiteBinding?

    public init(seed: Data) throws {
        guard seed.count == 32 else { throw SigningValidationError.invalidKey }
        do { key = try Curve25519.Signing.PrivateKey(rawRepresentation: seed) }
        catch { throw SigningValidationError.invalidKey }
    }

    public static let maximumPEMBytes = 12_288

    public init(pem: String) throws {
        guard pem.utf8.count <= Self.maximumPEMBytes else { throw SigningValidationError.invalidKey }
        var remaining = pem.trimmingCharacters(in: .whitespacesAndNewlines)
        func block(_ type: String) throws -> Data {
            let begin = "-----BEGIN \(type)-----", end = "-----END \(type)-----"
            guard remaining.hasPrefix(begin), let range = remaining.range(of: end) else { throw SigningValidationError.invalidKey }
            let body = remaining[..<range.lowerBound].dropFirst(begin.count)
            let encoded = String(String.UnicodeScalarView(body.unicodeScalars.filter { ![9, 10, 13, 32].contains($0.value) }))
            guard let bytes = Data(base64Encoded: encoded), bytes.base64EncodedString() == encoded else {
                throw SigningValidationError.invalidKey
            }
            remaining = remaining[range.upperBound...].trimmingCharacters(in: .whitespacesAndNewlines)
            return bytes
        }
        func privateSeed(_ prefix: [UInt8]) throws -> Data {
            let der = try block("PRIVATE KEY")
            guard der.count == prefix.count + 32, der.starts(with: prefix) else { throw SigningValidationError.invalidKey }
            return Data(der.suffix(32))
        }
        // Exact RFC 8410 Ed25519 and seed-only ML-DSA-65 PKCS#8 encodings.
        try self.init(seed: privateSeed([0x30,0x2e,2,1,0,0x30,5,6,3,0x2b,0x65,0x70,4,0x22,4,0x20]))
        if !remaining.isEmpty {
            let seed = try privateSeed([0x30,0x34,2,1,0,0x30,0x0b,6,9,0x60,0x86,0x48,1,0x65,3,4,3,0x12,4,0x22,0x80,0x20])
            binding = try SiteBinding(seed: seed, raw: block("CROPTOP BINDING"), site: self)
            guard remaining.isEmpty else { throw SigningValidationError.invalidKey }
        }
    }

    // Keep both seeds and the verified binding in a single device-only Keychain
    // item. A 32-byte item is the original unbound Ed25519 seed.
    public var keychainData: Data {
        guard let binding else { return seed }
        return Data([1]) + seed + binding.seed + binding.raw
    }

    public init(keychainData data: Data) throws {
        if data.count == 32 { try self.init(seed: data); return }
        guard data.count > 65, data.count <= Self.maximumPEMBytes, data.first == 1 else { throw SigningValidationError.invalidKey }
        try self.init(seed: Data(data.dropFirst().prefix(32)))
        binding = try SiteBinding(seed: Data(data.dropFirst(33).prefix(32)), raw: Data(data.dropFirst(65)), site: self)
    }

    func authorization(_ payload: Data, domain: SiteAuthorization) throws -> [String: String] {
        guard let binding else { return [domain.signatureField: try sign(payload).base64EncodedString()] }
        let message = Data("croptop-site-auth-v1\0".utf8) + Data(SHA256.hash(data: binding.raw)) + payload
        return [domain.signatureField: try sign(message).base64EncodedString(),
                "binding": binding.raw.base64EncodedString(),
                "sig_mldsa": try binding.sign(message, domain: domain.rawValue).base64EncodedString()]
    }

    func commitFields(_ proposal: ValidatedProposal) throws -> [String: String] {
        guard proposal.ipns == ipns else { throw SigningValidationError.invalidProposal("the site changed") }
        var fields = try authorization(proposal.pushPayload, domain: .push)
        guard let binding else {
            fields["recordSignature"] = try sign(proposal.recordPayload).base64EncodedString()
            return fields
        }
        guard proposal.supportsCoSigning else {
            throw SigningValidationError.invalidProposal("the IPNS update cannot be co-signed")
        }

        // Preserve all five validated fields byte for byte. The extra key sorts
        // last in canonical DAG-CBOR. Its value is a 3,309-byte ML-DSA proof.
        let prefix = ValidatedProposal.prefix
        let proof = try binding.sign(cid + proposal.recordPayload, domain: "ipns-ml-dsa-65-v1")
        var body = Data([0xa6]) + proposal.recordPayload.dropFirst(prefix.count + 1)
        body += Data([0x6e]) + Data("_ipnsMLDSA65v1".utf8) + Data([0x59, 0x0c, 0xed]) + proof
        let signature = try sign(prefix + body)
        // Protobuf SignatureV2 (8), Data (9). With this fixed proof and a
        // proposal of at most 1 KiB the body length is always a two-byte varint.
        let header = Data([0x4a, UInt8(body.count & 127) | 128, UInt8(body.count >> 7)])
        fields["signedRecord"] = (Data([0x42, 64]) + signature + header + body).base64EncodedString()
        return fields
    }

    public var seed: Data { key.rawRepresentation }
    public var publicKey: Data { key.publicKey.rawRepresentation }

    var cid: Data {
        // CIDv1/libp2p-key + identity multihash of the Ed25519 public-key
        // protobuf (field 1 type=1, field 2 32 raw bytes), in lower base36.
        let cid = [UInt8]([0x01, 0x72, 0x00, 0x24, 0x08, 0x01, 0x12, 0x20]) + publicKey
        return Data(cid)
    }

    public var ipns: String {
        "k" + Self.base36(Array(cid))
    }

    public func sign(_ payload: Data) throws -> Data { try key.signature(for: payload) }

    private static func base36(_ bytes: [UInt8]) -> String {
        let alphabet = Array("0123456789abcdefghijklmnopqrstuvwxyz".utf8)
        var remainderBytes = bytes
        var digits = [UInt8]()
        while !remainderBytes.isEmpty {
            var quotient = [UInt8]()
            var carry = 0
            for byte in remainderBytes {
                let value = carry * 256 + Int(byte)
                let next = value / 36
                carry = value % 36
                if next != 0 || !quotient.isEmpty { quotient.append(UInt8(next)) }
            }
            digits.append(alphabet[carry])
            remainderBytes = quotient
        }
        return String(decoding: digits.reversed(), as: UTF8.self)
    }
}

public enum SessionChallengeValidator {
    /// Return only the exact, locally reconstructed challenge bytes to sign.
    public static func validate(id: String, message: String, expiresAt: Int64,
                                origin: URL, ipns: String, now: Date = Date()) throws -> Data {
        let originText = try validatedOrigin(origin)
        let allowedID = CharacterSet(charactersIn: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_")
        guard (16...128).contains(id.utf8.count), id.unicodeScalars.allSatisfy(allowedID.contains),
              ipns.hasPrefix("k51"), ipns.utf8.count == 62,
              ipns.utf8.allSatisfy({ (97...122).contains($0) || (48...57).contains($0) }),
              Double(expiresAt) > now.timeIntervalSince1970,
              Double(expiresAt) <= now.timeIntervalSince1970 + 600 else {
            throw SigningValidationError.invalidChallenge
        }
        let expected = "croptop-mobile-session\n\(originText)\n\(ipns)\n\(id)\n\(expiresAt)"
        guard message == expected else { throw SigningValidationError.invalidChallenge }
        return Data(expected.utf8)
    }

    public static func validatedOrigin(_ origin: URL) throws -> String {
        guard let parts = URLComponents(url: origin, resolvingAgainstBaseURL: false),
              let host = parts.host, !host.isEmpty,
              parts.user == nil, parts.password == nil, parts.query == nil, parts.fragment == nil,
              parts.path.isEmpty || parts.path == "/",
              parts.scheme == "https" || (parts.scheme == "http" &&
                  ["localhost", "127.0.0.1", "::1", "[::1]"].contains(host)) else {
            throw SigningValidationError.invalidOrigin
        }
        var canonical = parts
        canonical.path = ""
        guard let result = canonical.string else { throw SigningValidationError.invalidOrigin }
        return result
    }
}
