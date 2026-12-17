package top.crop.mobile

import org.bouncycastle.crypto.params.Ed25519PrivateKeyParameters
import org.bouncycastle.crypto.signers.Ed25519Signer
import org.bouncycastle.crypto.params.ParametersWithContext
import org.bouncycastle.crypto.params.ParametersWithRandom
import org.bouncycastle.pqc.crypto.mldsa.MLDSAParameters
import org.bouncycastle.pqc.crypto.mldsa.MLDSAPrivateKeyParameters
import org.bouncycastle.pqc.crypto.mldsa.MLDSASigner
import org.json.JSONObject
import java.math.BigInteger
import java.net.URI
import java.security.MessageDigest
import java.time.Instant
import java.util.Base64

/** All bytes signed by this client pass through this protocol boundary. */
object Protocol {
    private val pkcs8Prefix = hexBytes("302e020100300506032b657004220420")
    private val recordPrefix = "ipns-signature:".toByteArray()
    private val ipnsPrefix = hexBytes("0172002408011220")
    fun decode(value: String): ByteArray = Base64.getDecoder().decode(value)
    fun encode(value: ByteArray): String = Base64.getEncoder().encodeToString(value)
    fun sha256(value: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(value).joinToString("") { "%02x".format(it) }

    const val MAX_PEM_BYTES = 12_288
    private const val ED_SIZE = 48
    private const val BINDING_OFFSET = ED_SIZE + 32
    private val pqPrefix = hexBytes("3034020100300b060960864801650304031204228020")
    private val pemBlock = Regex("""-----BEGIN (PRIVATE KEY|CROPTOP BINDING)-----\s*([A-Za-z0-9+/=\r\n]+)-----END \1-----""")

    // Preserve existing wrapped Ed25519 DER. A bound site appends the 32-byte
    // ML-DSA seed and exact signed binding inside the same authenticated blob.
    fun importPem(pem: String): ByteArray {
        require(pem.length <= MAX_PEM_BYTES) { "Site key file is too large." }
        var rest = pem.trim()
        fun readBlock(type: String): ByteArray {
            val block = pemBlock.matchAt(rest, 0)
            require(block != null && block.groupValues[1] == type) { "Choose the complete Croptop site key backup." }
            rest = rest.substring(block.range.last + 1).trimStart()
            val text = block.groupValues[2].replace("\n", "").replace("\r", "")
            return decode(text).also { require(encode(it) == text) }
        }
        val ed = readBlock("PRIVATE KEY")
        require(ed.size == ED_SIZE)
        key(ed)
        if (rest.isEmpty()) return ed
        try {
            val pq = readBlock("PRIVATE KEY")
            try {
                require(pq.size == pqPrefix.size + 32 && pq.copyOfRange(0, pqPrefix.size).contentEquals(pqPrefix)) {
                    "Expected an ML-DSA-65 PKCS8 seed."
                }
                val binding = readBlock("CROPTOP BINDING")
                require(rest.isEmpty())
                val bundle = ByteArray(BINDING_OFFSET + binding.size)
                ed.copyInto(bundle)
                pq.copyInto(bundle, ED_SIZE, pqPrefix.size)
                binding.copyInto(bundle, BINDING_OFFSET)
                try {
                    verifyBinding(bundle, binding)
                    return bundle
                } catch (e: Exception) {
                    bundle.fill(0)
                    throw IllegalArgumentException("The site binding does not match both private keys.", e)
                }
            } finally { pq.fill(0) }
        } finally { ed.fill(0) }
    }

    private fun key(der: ByteArray): Ed25519PrivateKeyParameters {
        require((der.size == ED_SIZE || der.size > BINDING_OFFSET) && der.copyOfRange(0, 16).contentEquals(pkcs8Prefix)) { "Invalid stored key." }
        return Ed25519PrivateKeyParameters(der, 16)
    }

    private fun pqKey(bundle: ByteArray): MLDSAPrivateKeyParameters {
        val seed = bundle.copyOfRange(ED_SIZE, BINDING_OFFSET)
        return try { MLDSAPrivateKeyParameters(MLDSAParameters.ml_dsa_65, seed) } finally { seed.fill(0) }
    }

    private fun verifyBinding(bundle: ByteArray, binding: ByteArray) {
        val envelope = Cbor(binding)
        val count = envelope.length(5)
        require(count == 3L || count == 4L)
        fun Cbor.field(id: Long) = require(length(0) == id)
        envelope.field(1)
        val body = envelope.bytes()
        envelope.field(2)
        val edSignature = envelope.bytes()
        envelope.field(3)
        val pqSignature = envelope.bytes()
        require(edSignature.size == 64 && pqSignature.size == 3309)
        if (count == 4L) {
            envelope.field(4)
            require(envelope.bytes().size == 3309)
        }
        require(envelope.done())
        val ed = key(bundle).generatePublicKey()
        val pq = pqKey(bundle)
        with(Cbor(body)) {
            require(length(5) == 6L)
            field(1); require(length(0) == 1L)
            field(2); require(bytes().contentEquals(ipnsPrefix + ed.encoded))
            field(3); require(text() == "ML-DSA-65")
            field(4); require(bytes().contentEquals(pq.publicKey))
            field(5); require(length(0) > 0)
            field(6); val sequence = length(0)
            require(sequence > 0 && (sequence > 1) == (count == 4L) && done())
        }
        val domain = "croptop-site-binding-v1".toByteArray()
        val message = domain + 0.toByte() + body
        Ed25519Signer().apply {
            init(false, ed)
            update(message, 0, message.size)
            require(verifySignature(edSignature))
        }
        MLDSASigner().apply {
            init(false, ParametersWithContext(pq.publicKeyParameters, domain))
            update(message, 0, message.size)
            require(verifySignature(pqSignature))
        }
    }

    fun identity(der: ByteArray): String = "k" + BigInteger(1, ipnsPrefix + key(der).generatePublicKey().encoded).toString(36)
    fun sign(der: ByteArray, payload: ByteArray): String {
        return encode(edSignature(der, payload))
    }

    private fun edSignature(der: ByteArray, payload: ByteArray): ByteArray {
        val signer = Ed25519Signer()
        signer.init(true, key(der))
        signer.update(payload, 0, payload.size)
        return signer.generateSignature()
    }

    fun origin(value: String): String {
        val uri = URI(value.trim().trimEnd('/'))
        require(uri.scheme == "https" && !uri.host.isNullOrEmpty() && uri.rawUserInfo == null && uri.rawQuery == null && uri.rawFragment == null && uri.rawPath.isNullOrEmpty()) { "Use an HTTPS publishing service address without a path or query." }
        return uri.toASCIIString()
    }

    fun challenge(origin: String, ipns: String, challenge: JSONObject, now: Long = Instant.now().epochSecond): ByteArray {
        val id = challenge.getString("id")
        val expires = challenge.getLong("expiresAt")
        require(id.matches(Regex("[A-Za-z0-9_-]{16,128}")) && expires > now && expires <= now + 600) { "The connection challenge expired. Check your phone clock and retry." }
        val expected = "croptop-mobile-session\n$origin\n$ipns\n$id\n$expires"
        require(challenge.getString("message") == expected) { "The service returned an invalid connection challenge." }
        return expected.toByteArray(Charsets.UTF_8)
    }

    data class Authorization(val signature: String, val binding: String? = null, val sigMLDSA: String? = null) {
        fun write(body: JSONObject, field: String): JSONObject = body.put(field, signature)
            .put("binding", binding).put("sig_mldsa", sigMLDSA)
    }

    enum class Purpose(val domain: String) {
        SESSION("croptop-site-session-v1"), PUSH("croptop-site-push-v1")
    }

    fun authorize(der: ByteArray, payload: ByteArray, purpose: Purpose): Authorization {
        if (der.size == ED_SIZE) return Authorization(sign(der, payload))
        val binding = der.copyOfRange(BINDING_OFFSET, der.size)
        val wrapped = "croptop-site-auth-v1\u0000".toByteArray() + MessageDigest.getInstance("SHA-256").digest(binding) + payload
        return Authorization(sign(der, wrapped), encode(binding), encode(pqSignature(der, purpose.domain, wrapped)))
    }

    private fun pqSignature(der: ByteArray, label: String, payload: ByteArray): ByteArray {
        val domain = label.toByteArray()
        val message = domain + 0.toByte() + payload
        val signer = MLDSASigner()
        signer.init(true, ParametersWithContext(ParametersWithRandom(pqKey(der)), domain))
        signer.update(message, 0, message.size)
        return signer.generateSignature()
    }

    class Signatures(val proposalId: String, private val record: String, private val push: Authorization) {
        fun body(): JSONObject {
            val field = if (push.binding == null) "recordSignature" else "signedRecord"
            return push.write(JSONObject().put("proposalId", proposalId).put(field, record), "pushSignature")
        }
    }

    fun validateOperation(draft: Draft, operation: JSONObject) {
        require(operation.getString("id") == draft.id && operation.getString("postID") == draft.id && operation.getString("ipns") == draft.ipns) { "The publication destination or identity changed." }
        require(operation.getString("title") == draft.title && operation.getString("caption") == draft.caption) { "The prepared text differs from this draft." }
    }

    fun validateText(draft: Draft, config: JSONObject) {
        require(draft.title.toByteArray(Charsets.UTF_8).size <= config.getInt("maxTitleBytes")) { "The title is too long. Shorten it before publishing." }
        require(draft.caption.toByteArray(Charsets.UTF_8).size <= config.getInt("maxCaptionBytes")) { "The caption is too long. Shorten it before publishing." }
    }

    fun matchesParent(operation: JSONObject, site: JSONObject): Boolean {
        val proposal = operation.getJSONObject("proposal")
        val sequence = site.getString("sequence")
        require(sequence.matches(Regex("0|[1-9][0-9]{0,18}")) && sequence.toLong() < Long.MAX_VALUE && validCID(site.getString("cid"))) { "The site returned an invalid current publication." }
        return site.getString("ipns") == operation.getString("ipns") && proposal.getString("parent") == site.getString("cid") && proposal.getString("sequence") == (sequence.toLong() + 1).toString()
    }

    fun validateProposal(draft: Draft, operation: JSONObject, image: ByteArray, expectedHost: String, now: Long = Instant.now().epochSecond, bound: Boolean = false): Pair<ByteArray, ByteArray> {
        validateOperation(draft, operation)
        require(operation.getString("state") == "needs_signature") { "This publication is not ready to sign." }
        require(operation.getString("mediaType") in setOf("image/png", "image/jpeg", "image/webp")) { "The prepared preview is not a supported still image." }
        require(operation.getString("mediaSHA256") == sha256(image)) { "The image preview does not match the publication." }
        val p = operation.getJSONObject("proposal")
        val cid = p.getString("cid")
        require(validCID(cid, bound) && validCID(p.getString("parent"))) { "Invalid publication content address." }
        val sequence = p.getString("sequence")
        require(sequence.matches(Regex("0|[1-9][0-9]{0,18}"))) { "Invalid publication sequence." }
        val seq = sequence.toLong()
        require(!bound || seq > 0) { "Invalid bound publication sequence." }
        val time = p.getLong("time")
        require(p.getString("host") == expectedHost && expectedHost.isNotBlank() && !expectedHost.contains('\n')) { "Unexpected publishing host." }
        require(p.getLong("expiresAt") > now && p.getLong("expiresAt") <= time + 600 && time <= now + 60 && time >= now - 600) { "The publication expired. Check your phone clock and prepare it again." }
        require(p.getString("id").matches(Regex("[A-Za-z0-9_-]{16,128}"))) { "Invalid proposal identity." }
        val push = decode(p.getString("pushPayload"))
        require(push.contentEquals("croptop-push\n$expectedHost\n${draft.ipns}\n$cid\n$sequence\n$time".toByteArray(Charsets.UTF_8))) { "Invalid host authorization." }
        val record = decode(p.getString("recordPayload"))
        validateRecord(record, cid, seq, now, time, p.getLong("expiresAt"), bound)
        return record to push
    }

    fun signProposal(der: ByteArray, draft: Draft, operation: JSONObject, image: ByteArray, host: String, now: Long = Instant.now().epochSecond): Signatures {
        require(identity(der) == draft.ipns) { "Reconnect the original site for this draft." }
        val bound = der.size != ED_SIZE
        val (record, push) = validateProposal(draft, operation, image, host, now, bound)
        val signed = if (bound) encode(coSignRecord(der, record)) else sign(der, record)
        return Signatures(operation.getJSONObject("proposal").getString("id"), signed, authorize(der, push, Purpose.PUSH))
    }

    private fun coSignRecord(der: ByteArray, record: ByteArray): ByteArray {
        val name = ipnsPrefix + key(der).generatePublicKey().encoded
        val proof = pqSignature(der, "ipns-ml-dsa-65-v1", name + record)
        require(proof.size == 3309)
        // Preserve the validated five fields exactly. The sixth key sorts last,
        // with a 14-byte text key and a 3309-byte CBOR byte string.
        val data = byteArrayOf(0xa6.toByte()) + record.copyOfRange(recordPrefix.size + 1, record.size) +
            0x6e.toByte() + "_ipnsMLDSA65v1".toByteArray() + byteArrayOf(0x59, 0x0c, 0xed.toByte()) + proof
        val signature = edSignature(der, recordPrefix + data)
        // Protobuf SignatureV2 (8) and Data (9). The data length always uses two varint bytes.
        require(data.size in 128..(10240 - 69))
        return byteArrayOf(0x42, 64) + signature +
            byteArrayOf(0x4a, (data.size or 128).toByte(), (data.size ushr 7).toByte()) + data
    }

    // Boxo's DAG-CBOR v2 map: exact keys/types, canonical integer/length encoding,
    // fixed TTL and validity type. Unknown/duplicate fields and trailing data fail.
    fun validateRecord(payload: ByteArray, cid: String, sequence: Long, now: Long, proposalTime: Long = now, proposalExpiry: Long = now, bound: Boolean = false) {
        val prefix = recordPrefix
        require(payload.size in prefix.size + 1..4096 && payload.copyOfRange(0, prefix.size).contentEquals(prefix)) { "Invalid IPNS signing domain." }
        val cbor = Cbor(payload.copyOfRange(prefix.size, payload.size))
        require(cbor.length(5) == 5L) { "Unexpected IPNS record fields." }
        val expectedKeys = listOf("TTL", "Value", "Sequence", "Validity", "ValidityType")
        var validity = ""
        for (key in expectedKeys) {
            require(cbor.text() == key) { "Noncanonical IPNS record fields." }
            when (key) {
                "TTL" -> require(cbor.length(0) == 60_000_000_000L) { "Unexpected IPNS TTL." }
                "Value" -> require(cbor.bytes().contentEquals("/ipfs/$cid".toByteArray(Charsets.UTF_8))) { "IPNS record points to another publication." }
                "Sequence" -> require(cbor.length(0) == sequence) { "IPNS sequence mismatch." }
                "Validity" -> validity = String(cbor.bytes(), Charsets.UTF_8)
                "ValidityType" -> require(cbor.length(0) == 0L) { "Unsupported IPNS validity." }
            }
        }
        require(cbor.done()) { "Trailing IPNS record data." }
        val instant = Instant.parse(validity)
        if (bound) {
            require(validity.matches(Regex("""[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{0,8}[1-9])?Z"""))) { "Noncanonical IPNS expiration." }
            require(instant.toString().take(19) == validity.take(19)) { "Invalid IPNS date." }
        }
        val validUntil = instant.epochSecond
        require(validUntil > maxOf(now, proposalExpiry) && validUntil <= proposalTime + 7200L * 3600 + 60) { "Invalid IPNS expiration." }
    }

    fun validCID(value: String, bound: Boolean = false): Boolean {
        if (!value.matches(Regex("b[a-z2-7]{58}"))) return false
        val alphabet = "abcdefghijklmnopqrstuvwxyz234567"
        val decoded = ArrayList<Int>()
        var bits = 0
        var buffer = 0
        for (character in value.substring(1)) {
            buffer = (buffer shl 5) or alphabet.indexOf(character)
            bits += 5
            if (bits >= 8) {
                bits -= 8
                decoded.add((buffer ushr bits) and 255)
                buffer = buffer and ((1 shl bits) - 1)
            }
        }
        val codecs = if (bound) setOf(0x55, 0x70) else setOf(0x55, 0x70, 0x71)
        return buffer == 0 && decoded.size == 36 && decoded[0] == 1 && decoded[1] in codecs && decoded[2] == 0x12 && decoded[3] == 32
    }

    private class Cbor(private val bytes: ByteArray) {
        private var index = 0
        private fun byte(): Int { require(index < bytes.size) { "Truncated IPNS record." }; return bytes[index++].toInt() and 255 }
        fun length(type: Int): Long {
            val header = byte()
            require(header ushr 5 == type) { "Invalid IPNS field type." }
            val small = header and 31
            if (small < 24) return small.toLong()
            val count = when (small) { 24 -> 1; 25 -> 2; 26 -> 4; 27 -> 8; else -> error("Indefinite IPNS fields are forbidden.") }
            var value = 0L
            repeat(count) { require(value <= Long.MAX_VALUE ushr 8) { "IPNS integer overflow." }; value = (value shl 8) or byte().toLong() }
            val minimum = when (count) { 1 -> 24L; 2 -> 256L; 4 -> 65536L; else -> 4294967296L }
            require(value >= minimum) { "Noncanonical IPNS encoding." }
            return value
        }
        private fun data(type: Int): ByteArray {
            val length = length(type)
            require(length <= bytes.size - index) { "Truncated IPNS field." }
            return bytes.copyOfRange(index, index + length.toInt()).also { index += length.toInt() }
        }
        fun text() = String(data(3), Charsets.UTF_8)
        fun bytes() = data(2)
        fun done() = index == bytes.size
    }

    private fun hexBytes(value: String): ByteArray = value.chunked(2).map { it.toInt(16).toByte() }.toByteArray()
}
