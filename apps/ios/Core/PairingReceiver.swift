import Foundation
import CroptopMLKEM
import Security

public struct PairingEnvelope: Decodable, Sendable {
    let v: Int?
    let kemPublicKey: String?
    let kemCiphertext: String?
    public let id: String
    public let origin: String
    public let ipns: String
    public let senderPublicKey: String
    public let receiverPublicKey: String?
    public let expiresAt: Int64
    public let state: String
    public let nonce: String?
    public let ciphertext: String?

    // Origin, ID, version and receiver are checked independently against local state.
    func matches(_ offer: PairingEnvelope) -> Bool {
        ipns == offer.ipns && senderPublicKey == offer.senderPublicKey &&
            expiresAt == offer.expiresAt && kemPublicKey == offer.kemPublicKey
    }
}

public struct ReceivedSite: Sendable {
    public let origin: URL
    public let name: String
    public let identity: SiteIdentity
}

/// Ephemeral receiver state deliberately remains in memory. A lost consume
/// response needs a new transfer; draft/operation recovery does not use it.
public actor PairingReceiver {
    public let origin: URL
    private let id: String
    private let capability: String
    private var envelope: PairingEnvelope?
    private var material: PairingMaterial?

    public init(link: String) throws {
        self.init(link: try PairingLink(link))
    }

    public init(link: PairingLink) {
        origin = link.origin; id = link.id; capability = link.capability
    }

    static let encapsulate: PairingCrypto.Encapsulate = { publicKey in
        guard publicKey.count == 1184 else { throw PairingCryptoError.invalidPublicKey }
        var coins = [UInt8](repeating: 0, count: 32)
        var ciphertext = [UInt8](repeating: 0, count: 1088)
        var secret = [UInt8](repeating: 0, count: 32)
        defer {
            coins.withUnsafeMutableBytes { _ = memset_s($0.baseAddress, $0.count, 0, $0.count) }
            secret.withUnsafeMutableBytes { _ = memset_s($0.baseAddress, $0.count, 0, $0.count) }
        }
        guard SecRandomCopyBytes(kSecRandomDefault, coins.count, &coins) == errSecSuccess,
              mlkem_enc_derand(&ciphertext, &secret, [UInt8](publicKey), coins) == 0 else {
            throw PairingCryptoError.invalidPublicKey
        }
        return (Data(ciphertext), Data(secret))
    }

    public func claim() async throws -> (ipns: String, code: String) {
        let offer = try await request()
        try validate(offer, receiver: nil)
        let claim = try PairingCrypto.hybridClaim(offer: offer, privateKey: .init(), encapsulate: Self.encapsulate)
        let response = try await request("claim", body: ["receiverPublicKey": claim.receiver, "kemCiphertext": claim.ciphertext])
        try validate(response, receiver: claim.receiver)
        guard response.state == "claimed", response.matches(offer), response.kemCiphertext == claim.ciphertext else {
            throw PairingCryptoError.invalidEnvelope
        }
        let material = claim.material
        self.material = material; envelope = response
        let code = material.code
        return (response.ipns, String(code.prefix(4)) + " " + String(code.suffix(4)))
    }

    public func consumeConfirmed() async throws -> ReceivedSite {
        guard let expected = envelope, let material else { throw MobileError.invalid("Start the connection again.") }
        let response = try await request("consume", body: ["confirmed": true])
        try validate(response, receiver: expected.receiverPublicKey)
        guard response.matches(expected), response.kemCiphertext == expected.kemCiphertext, response.state == "consumed",
              let nonce = response.nonce, let ciphertext = response.ciphertext else {
            throw MobileError.invalid("The connection response changed. Create a new connection link.")
        }
        let plaintext = try PairingCrypto.decrypt(nonce: nonce, ciphertext: ciphertext, material: material)
        struct Transfer: Decodable { let version: Int; let origin: String; let ipns: String; let name: String; let pem: String }
        let transfer = try JSONDecoder().decode(Transfer.self, from: plaintext)
        let identity = try SiteIdentity(pem: transfer.pem)
        guard transfer.version == 1, transfer.origin == origin.absoluteString,
              transfer.ipns == expected.ipns, identity.ipns == expected.ipns else {
            throw MobileError.invalid("The received key does not belong to the confirmed site.")
        }
        return ReceivedSite(origin: origin, name: transfer.name, identity: identity)
    }

    private func validate(_ response: PairingEnvelope, receiver: String?) throws {
        let now = Int64(Date().timeIntervalSince1970)
        guard response.v == 2 else {
            throw MobileError.invalid("Update Croptop on both devices and start a new connection.")
        }
        guard response.id == id, response.origin == origin.absoluteString,
              response.receiverPublicKey == receiver,
              response.expiresAt > now, response.expiresAt <= now + 660,
              response.ipns.hasPrefix("k51"), response.ipns.count < 100 else {
            throw MobileError.invalid("The connection is expired or belongs to another destination.")
        }
    }

    private func request(_ action: String? = nil, body: [String: Any] = [:]) async throws -> PairingEnvelope {
        let url = origin.appendingPathComponent("v0/mobile/pairings/\(id)")
        var request = URLRequest(url: action.map { url.appendingPathComponent($0) } ?? url)
        request.timeoutInterval = 30
        if action != nil {
            var fields = body
            fields["v"] = 2
            request.httpMethod = "POST"
            request.httpBody = try JSONSerialization.data(withJSONObject: fields)
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        request.setValue(capability, forHTTPHeaderField: "X-Croptop-Pairing")
        let config = URLSessionConfiguration.ephemeral; config.httpCookieStorage = nil; config.urlCache = nil
        let session = URLSession(configuration: config, delegate: NoRedirects(), delegateQueue: nil)
        defer { session.invalidateAndCancel() }
        let (stream, rawResponse) = try await session.bytes(for: request)
        var data = Data()
        for try await byte in stream {
            guard data.count < 32_768 else { throw PairingCryptoError.invalidEnvelope }
            data.append(byte)
        }
        guard let response = rawResponse as? HTTPURLResponse, (200..<300).contains(response.statusCode) else {
            struct Failure: Decodable { let error: String; let code: String }
            let error = try? JSONDecoder().decode(Failure.self, from: data)
            throw MobileError.service((rawResponse as? HTTPURLResponse)?.statusCode ?? 0, error?.code ?? "pairing_error", error?.error ?? "The connection could not finish. Confirm on your publisher, then try again.")
        }
        return try JSONDecoder().decode(PairingEnvelope.self, from: data)
    }
}
