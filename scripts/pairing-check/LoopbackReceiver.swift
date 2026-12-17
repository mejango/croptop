// Standalone executable for disposable Go fixtures. Never included in the app.
import Foundation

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
            let receiver = PairingReceiver(link: try PairingLink(link))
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
