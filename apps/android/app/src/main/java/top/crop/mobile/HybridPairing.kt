package top.crop.mobile

import org.bouncycastle.math.ec.rfc7748.X25519
import org.bouncycastle.pqc.crypto.mlkem.MLKEMGenerator
import org.bouncycastle.pqc.crypto.mlkem.MLKEMParameters
import org.bouncycastle.pqc.crypto.mlkem.MLKEMPublicKeyParameters
import org.json.JSONObject
import java.security.SecureRandom
import java.time.Instant

/** New connections require pairing v2. The caller supplies the approved link and capability-bound transport. */
internal class HybridPairing(
    private val random: SecureRandom = SecureRandom(),
    private val now: () -> Long = { Instant.now().epochSecond },
) {
    fun claim(
        origin: String,
        id: String,
        request: (String, JSONObject?) -> JSONObject,
    ): Pending {
        require(origin.isNotBlank() && !origin.contains('\n') && !origin.contains('\r') && PairingProtocol.validIdentifier(id))
        val offer = request("", null)
        require(offer.has("v") && PairingProtocol.integer(offer, "v") == 2L) {
            "Update Croptop on both devices and start a new connection."
        }
        require(offer.get("state") == "waiting" && !offer.has("receiverPublicKey") && !offer.has("kemCiphertext"))
        require(!offer.has("nonce") && !offer.has("ciphertext"))
        require(offer.get("origin") == origin && offer.get("id") == id)
        val ipns = offer.get("ipns") as String
        require(PairingProtocol.validSite(ipns))
        val expires = PairingProtocol.integer(offer, "expiresAt")
        PairingProtocol.validateExpiry(expires, now())
        val sender = offer.get("senderPublicKey") as String
        val kem = offer.get("kemPublicKey") as String
        val peer = PairingProtocol.canonicalBase64(sender)
        val encoded = PairingProtocol.canonicalBase64(kem)
        require(peer.size == 32 && encoded.size == 1184)
        val input = ByteArray(64)
        val receiver: String
        val ciphertext: String
        val transcript: String
        val (key, code) = try {
            receiver = agree(peer, input)
            ciphertext = encapsulate(encoded, input)
            transcript = listOf("croptop-pairing-v2", origin, id, ipns, expires.toString(), sender,
                kem, receiver, ciphertext).joinToString("\n")
            PairingProtocol.derive(input, transcript, 2)
        } finally {
            input.fill(0)
        }
        try {
            val fields = mapOf("origin" to origin, "id" to id, "ipns" to ipns, "senderPublicKey" to sender,
                "kemPublicKey" to kem, "receiverPublicKey" to receiver, "kemCiphertext" to ciphertext)
            fun verify(response: JSONObject, state: String) {
                require(PairingProtocol.integer(response, "v") == 2L && response.get("state") == state)
                if (state == "claimed") require(!response.has("nonce") && !response.has("ciphertext"))
                require(PairingProtocol.integer(response, "expiresAt") == expires)
                require(fields.all { (field, expected) -> response.get(field) == expected })
                PairingProtocol.validateExpiry(expires, now())
            }
            val claim = JSONObject().put("v", 2).put("receiverPublicKey", receiver)
                .put("kemCiphertext", ciphertext)
            verify(request("/claim", claim), "claimed")
            val details = PairingProtocol.Claim(transcript, code, ipns, expires)
            return Pending(details, key, now, request) { response ->
                verify(response, "consumed")
                PairingProtocol.decryptSite(response, key, transcript, origin, ipns)
            }
        } catch (error: Exception) {
            key.fill(0)
            throw error
        }
    }

    /** Keep the claim through a pending response. Never hold a lock across network IO. */
    class Pending(
        val details: PairingProtocol.Claim,
        private val key: ByteArray,
        private val now: () -> Long,
        private val request: (String, JSONObject?) -> JSONObject,
        private val decrypt: (JSONObject) -> String,
    ) : AutoCloseable {
        @Volatile private var closed = false

        fun consumeConfirmed(): String {
            check(!closed)
            PairingProtocol.validateExpiry(details.expiresAt, now())
            val response = request("/consume", JSONObject().put("v", 2).put("confirmed", true))
            return synchronized(this) {
                check(!closed)
                try { decrypt(response) } finally { close() }
            }
        }

        @Synchronized override fun close() {
            closed = true
            key.fill(0)
        }
    }

    private fun agree(peer: ByteArray, input: ByteArray): String {
        val privateKey = ByteArray(32)
        try {
            X25519.generatePrivateKey(random, privateKey)
            val receiver = ByteArray(32)
            X25519.generatePublicKey(privateKey, 0, receiver, 0)
            require(X25519.calculateAgreement(privateKey, 0, peer, 0, input, 0))
            return Protocol.encode(receiver)
        } finally {
            privateKey.fill(0)
        }
    }

    private fun encapsulate(encoded: ByteArray, input: ByteArray): String {
        val publicKey = MLKEMPublicKeyParameters(MLKEMParameters.ml_kem_768, encoded)
        val result = MLKEMGenerator(random).generateEncapsulated(publicKey)
        try {
            val secret = result.secret
            try {
                require(secret.size == 32)
                secret.copyInto(input, 32)
            } finally {
                secret.fill(0)
            }
            return Protocol.encode(result.encapsulation)
        } finally {
            result.destroy()
        }
    }
}
