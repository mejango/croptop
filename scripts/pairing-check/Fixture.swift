// Public conformance vector only. The fixed randomness is never a production input.
import Foundation

struct Fixture: Decodable {
    let kemPublicKey, kemRandomness, kemCiphertext, kemSecret: Data
}

let fixture = try JSONDecoder().decode(Fixture.self, from: Data(contentsOf: URL(fileURLWithPath: CommandLine.arguments[1])))
let coins = [UInt8](fixture.kemRandomness)
let pk = [UInt8](fixture.kemPublicKey)
precondition(pk.count == 1184 && coins.count == 32)
var ct = [UInt8](repeating: 0, count: 1088)
var secret = [UInt8](repeating: 0, count: 32)
precondition(mlkem_enc_derand(&ct, &secret, pk, coins) == 0)
precondition(Data(ct) == fixture.kemCiphertext && Data(secret) == fixture.kemSecret)
let invalid = [UInt8](repeating: 255, count: pk.count)
precondition(mlkem_enc_derand(&ct, &secret, invalid, coins) != 0)
print("Swift ML-KEM-768 fixture and invalid key check passed")
