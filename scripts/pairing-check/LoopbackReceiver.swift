// Standalone executable for disposable Go fixtures. Never included in the app.
import Foundation
import Security

@main
enum LoopbackReceiver {
    static let link = readLine() ?? ""
    static let origin: URL = {
        guard let port = URLComponents(string: link)?.port, (1...65535).contains(port),
              let url = URL(string: "http://127.0.0.1:\(port)") else { exit(1) }
        return url
    }()

    static func main() async {
        do {
            let receiver = PairingReceiver(link: try PairingLink(link)) { publicKey in
                guard publicKey.count == 1184 else { throw PairingCryptoError.invalidPublicKey }
                var coins = [UInt8](repeating: 0, count: 32)
                var ciphertext = [UInt8](repeating: 0, count: 1088)
                var secret = [UInt8](repeating: 0, count: 32)
                guard SecRandomCopyBytes(kSecRandomDefault, coins.count, &coins) == errSecSuccess,
                      mlkem_enc_derand(&ciphertext, &secret, [UInt8](publicKey), coins) == 0 else {
                    throw PairingCryptoError.invalidPublicKey
                }
                return (Data(ciphertext), Data(secret))
            }
            let claim = try await receiver.claim()
            print(claim.code.replacingOccurrences(of: " ", with: ""))
            fflush(stdout)
            guard readLine() == "confirmed" else { exit(1) }
            let received = try await receiver.consumeConfirmed()
            print(received.identity.ipns)
        } catch {
            exit(1)
        }
    }
}
