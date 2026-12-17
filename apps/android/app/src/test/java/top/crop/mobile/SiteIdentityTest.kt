package top.crop.mobile

import org.bouncycastle.crypto.params.ParametersWithContext
import org.bouncycastle.pqc.crypto.mldsa.MLDSAParameters
import org.bouncycastle.pqc.crypto.mldsa.MLDSAPrivateKeyParameters
import org.bouncycastle.pqc.crypto.mldsa.MLDSASigner
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import java.security.MessageDigest

class SiteIdentityTest {
    private val vector = JSONObject(requireNotNull(javaClass.getResourceAsStream("/site-identity-v1.json")).bufferedReader().use { it.readText() })
    private val pem = vector.getString("pem")
    private val binding = Protocol.decode(vector.getString("binding"))
    private val msg = Protocol.decode(vector.getString("msg"))

    @Test fun signaturesMatchGoAndCannotBeStrippedOrReusedAcrossPurposes() {
        val bundle = Protocol.importPem(pem)
        assertEquals(vector.getString("name"), Protocol.identity(bundle))
        val key = MLDSAPrivateKeyParameters(MLDSAParameters.ml_dsa_65, bundle.copyOfRange(48, 80)).publicKeyParameters
        val digest = MessageDigest.getInstance("SHA-256").digest(binding)
        val wrapped = "croptop-site-auth-v1\u0000".toByteArray() + digest + msg
        fun verifies(domain: String, encoded: String): Boolean {
            val context = domain.toByteArray()
            val bytes = context + 0.toByte() + wrapped
            val signer = MLDSASigner()
            signer.init(false, ParametersWithContext(key, context))
            signer.update(bytes, 0, bytes.size)
            return signer.verifySignature(Protocol.decode(encoded))
        }
        val push = Protocol.authorize(bundle, msg, Protocol.Purpose.PUSH).write(JSONObject(), "pushSignature")
        val session = Protocol.authorize(bundle, msg, Protocol.Purpose.SESSION).write(JSONObject(), "signature")
        assertEquals(vector.getString("binding"), push.getString("binding"))
        assertEquals(vector.getString("binding"), session.getString("binding"))
        assertEquals(vector.getString("pushEd"), push.getString("pushSignature"))
        assertEquals(Protocol.sign(bundle, wrapped), session.getString("signature"))
        assertNotEquals(Protocol.sign(bundle, msg), push.getString("pushSignature"))
        assertTrue(verifies("croptop-site-push-v1", vector.getString("pushMLDSA")))
        assertTrue(verifies("croptop-site-push-v1", push.getString("sig_mldsa")))
        assertFalse(verifies("croptop-site-session-v1", push.getString("sig_mldsa")))
        assertTrue(verifies("croptop-site-session-v1", session.getString("sig_mldsa")))
        assertFalse(session.toString().contains("PRIVATE KEY"))
    }

    @Test fun incompleteMismatchedOrMalformedBundleFailsClosed() {
        val keys = pem.substringBefore("-----BEGIN CROPTOP BINDING")
        fun withBinding(data: ByteArray) = keys + "-----BEGIN CROPTOP BINDING-----\n" +
            Protocol.encode(data) + "\n-----END CROPTOP BINDING-----\n"
        fun reject(input: String) = assertThrows(Exception::class.java) { Protocol.importPem(input) }
        reject(keys)
        reject(pem + pem)
        reject(withBinding(binding + 0.toByte()))
        reject(withBinding(Protocol.decode(vector.getString("toBinding"))))
        for (i in listOf(0, binding.size / 2, binding.lastIndex)) {
            reject(withBinding(binding.clone().apply { this[i] = (this[i].toInt() xor 1).toByte() }))
        }
        val blocks = Regex("-----BEGIN PRIVATE KEY-----([^-]+)-----END PRIVATE KEY-----").findAll(pem).toList()
        assertEquals(2, blocks.size)
        for (block in blocks) {
            val key = Protocol.decode(block.groupValues[1].filterNot(Char::isWhitespace))
            key[key.lastIndex] = (key.last().toInt() xor 1).toByte()
            reject(pem.replace(block.groupValues[1], "\n" + Protocol.encode(key) + "\n"))
        }
    }

    @Test fun singleKeyRestoresLegacySigningOnly() {
        val legacy = Protocol.importPem(pem.substringBefore("-----END PRIVATE KEY-----") + "-----END PRIVATE KEY-----")
        assertEquals(48, legacy.size)
        val body = Protocol.authorize(legacy, msg, Protocol.Purpose.PUSH).write(JSONObject(), "pushSignature")
        assertEquals(1, body.length())
        assertEquals(Protocol.sign(legacy, msg), body.getString("pushSignature"))
    }
}
