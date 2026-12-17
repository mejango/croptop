package top.crop.mobile;

import java.nio.ByteBuffer;
import java.security.MessageDigest;
import java.security.SecureRandom;
import java.util.Base64;
import java.util.Locale;
import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;
import org.bouncycastle.crypto.digests.SHA256Digest;
import org.bouncycastle.crypto.generators.HKDFBytesGenerator;
import org.bouncycastle.crypto.params.HKDFParameters;
import org.bouncycastle.math.ec.rfc7748.X25519;
import org.bouncycastle.pqc.crypto.mlkem.MLKEMGenerator;
import org.bouncycastle.pqc.crypto.mlkem.MLKEMParameters;
import org.bouncycastle.pqc.crypto.mlkem.MLKEMPublicKeyParameters;
import org.json.JSONObject;
import org.junit.Test;

import static java.nio.charset.StandardCharsets.UTF_8;
import static org.junit.Assert.*;

public class PairingV2FixtureTest {
    private static byte[] bytes(JSONObject obj, String key) {
        return Base64.getDecoder().decode(obj.getString(key));
    }

    private static byte[] derive(byte[] input, byte[] salt, String label, int size) {
        var hkdf = new HKDFBytesGenerator(new SHA256Digest());
        hkdf.init(new HKDFParameters(input, salt, ("croptop-pairing-" + label + "-v2").getBytes(UTF_8)));
        byte[] result = new byte[size];
        hkdf.generateBytes(result, 0, size);
        return result;
    }

    @Test public void proposedPhoneEncapsulationAndEnvelope() throws Exception {
        JSONObject f;
        try (var stream = getClass().getResourceAsStream("/mobile-pairing-v2.json")) {
            assertNotNull(stream);
            f = new JSONObject(new String(stream.readAllBytes(), UTF_8));
        }
        assertEquals(2, f.getInt("v"));
        var i = f.getJSONObject("info");
        var pub = new MLKEMPublicKeyParameters(MLKEMParameters.ml_kem_768, bytes(f, "kemPublicKey"));
        // Deterministic encapsulation for this public test vector only.
        var kem = new MLKEMGenerator(new SecureRandom()).internalGenerateEncapsulated(pub, bytes(f, "kemRandomness"));
        assertArrayEquals(bytes(f, "kemCiphertext"), kem.getEncapsulation());
        assertArrayEquals(bytes(f, "kemSecret"), kem.getSecret());
        byte[] input = new byte[64];
        assertTrue(X25519.calculateAgreement(bytes(f, "receiverPrivateKey"), 0, bytes(i, "senderPublicKey"), 0, input, 0));
        System.arraycopy(kem.getSecret(), 0, input, 32, 32);
        byte[] aad = String.join("\n", "croptop-pairing-v2", i.getString("origin"), i.getString("id"),
            i.getString("ipns"), Long.toString(i.getLong("expiresAt")), i.getString("senderPublicKey"),
            f.getString("kemPublicKey"), i.getString("receiverPublicKey"), f.getString("kemCiphertext")).getBytes(UTF_8);
        byte[] salt = MessageDigest.getInstance("SHA-256").digest(aad);
        byte[] key = derive(input, salt, "key", 32);
        assertArrayEquals(bytes(f, "aesKey"), key);
        long code = Integer.toUnsignedLong(ByteBuffer.wrap(derive(input, salt, "code", 4)).getInt());
        assertEquals(f.getString("confirmationCode"), String.format(Locale.ROOT, "%08d", code % 100000000));
        var aes = Cipher.getInstance("AES/GCM/NoPadding");
        aes.init(Cipher.DECRYPT_MODE, new SecretKeySpec(key, "AES"), new GCMParameterSpec(128, bytes(f, "nonce")));
        aes.updateAAD(aad);
        assertArrayEquals(f.getString("plaintext").getBytes(UTF_8), aes.doFinal(bytes(f, "ciphertext")));
    }
}
