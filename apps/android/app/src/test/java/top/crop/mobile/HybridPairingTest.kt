package top.crop.mobile

import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Test
import java.security.SecureRandom

class HybridPairingTest {
    private val fixture = JSONObject(requireNotNull(javaClass.getResourceAsStream("/mobile-pairing-v2.json")).bufferedReader().use { it.readText() })
    private val info = fixture.getJSONObject("info")
    private val origin = info.getString("origin")
    private val id = info.getString("id")
    private var now = info.getLong("expiresAt") - 600
    private fun offer() = JSONObject(info.toString()).apply {
        remove("receiverPublicKey")
        put("state", "waiting")
        put("v", 2)
        put("kemPublicKey", fixture.getString("kemPublicKey"))
    }

    private fun receiver(): HybridPairing {
        // Only the fixture supplies deterministic bytes. Exercise normal BC encapsulation.
        val random = object : SecureRandom() {
            private val inputs = listOf("receiverPrivateKey", "kemRandomness").iterator()
            override fun nextBytes(bytes: ByteArray) {
                Protocol.decode(fixture.getString(inputs.next())).copyInto(bytes)
            }
        }
        return HybridPairing(random) { now }
    }

    private fun exchange(
        change: (String, JSONObject) -> Unit = { _, _ -> },
        confirm: (PairingProtocol.Claim) -> Boolean = { fail("Unexpected confirmation"); false },
    ) {
        val response = offer()
        fun request(action: String, body: JSONObject?): JSONObject {
            when (action) {
                "" -> assertNull(body)
                "/claim" -> {
                    requireNotNull(body)
                    assertEquals(2, body.getInt("v"))
                    assertEquals(info.getString("receiverPublicKey"), body.getString("receiverPublicKey"))
                    assertEquals(fixture.getString("kemCiphertext"), body.getString("kemCiphertext"))
                    response.put("state", "claimed").put("receiverPublicKey", body.getString("receiverPublicKey"))
                        .put("kemCiphertext", body.getString("kemCiphertext"))
                }
                "/consume" -> {
                    requireNotNull(body)
                    assertEquals(2, body.getInt("v"))
                    assertTrue(body.getBoolean("confirmed"))
                    response.put("state", "consumed")
                }
                else -> fail("Unexpected action")
            }
            change(action, response)
            return response
        }
        receiver().claim(origin, id, ::request).use { pending ->
            require(confirm(pending.details))
            pending.consumeConfirmed()
        }
    }

    @Test fun matchesFixtureAndStopsOnCancellation() {
        var asked = false
        assertThrows(IllegalArgumentException::class.java) {
            exchange { claim ->
                asked = true
                assertEquals(fixture.getString("confirmationCode"), claim.confirmationCode)
                false
            }
        }
        assertTrue(asked)
    }

    @Test fun rejectsInvalidOffers() {
        for ((field, value) in listOf("v" to 1, "v" to "2", "origin" to "https://example.com", "id" to "wrong",
            "expiresAt" to now, "expiresAt" to now + 601, "senderPublicKey" to Protocol.encode(ByteArray(32)),
            "kemPublicKey" to Protocol.encode(ByteArray(1184) { -1 }), "kemPublicKey" to fixture.getString("kemPublicKey").trimEnd('='))) {
            assertThrows(field, IllegalArgumentException::class.java) {
                exchange(change = { action, response ->
                    assertEquals("", action)
                    response.put(field, value)
                })
            }
        }
    }

    @Test fun checksClaimAndConsumeBeforeAcceptingEither() {
        for (phase in listOf("/claim", "/consume")) {
            for (field in listOf("v", "id", "origin", "ipns", "expiresAt", "senderPublicKey", "kemPublicKey", "receiverPublicKey", "kemCiphertext")) {
                var changed = false
                assertThrows(field, IllegalArgumentException::class.java) {
                    exchange({ action, response ->
                        if (action == phase) {
                            changed = true
                            response.put(field, 1)
                        }
                    }) {
                        assertEquals("/consume", phase)
                        true
                    }
                }
                assertTrue(changed)
            }
        }
    }

    @Test fun expiryDuringConfirmationPreventsConsumption() {
        assertThrows(IllegalArgumentException::class.java) {
            exchange({ action, _ -> assertNotEquals("/consume", action) }) {
                now += 600
                true
            }
        }
    }

    @Test fun pendingRetryKeepsClaimAndCloseStopsRequests() {
        var attempts = 0
        val pending = receiver().claim(origin, id) { action, body ->
            when (action) {
                "" -> offer()
                "/claim" -> offer().put("state", "claimed")
                    .put("receiverPublicKey", requireNotNull(body).getString("receiverPublicKey"))
                    .put("kemCiphertext", body.getString("kemCiphertext"))
                "/consume" -> {
                    assertTrue(requireNotNull(body).getBoolean("confirmed"))
                    attempts++
                    throw java.io.IOException("pending")
                }
                else -> error("Unexpected action")
            }
        }
        repeat(2) {
            assertThrows(java.io.IOException::class.java) { pending.consumeConfirmed() }
        }
        pending.close()
        assertThrows(IllegalStateException::class.java) { pending.consumeConfirmed() }
        assertEquals(2, attempts)
    }

    @Test fun legacyOfferRequiresUpdateBeforeClaim() {
        val error = assertThrows(IllegalArgumentException::class.java) {
            exchange(change = { action, response ->
                assertEquals("", action)
                response.remove("v")
            })
        }
        assertTrue(error.message.orEmpty().contains("Update Croptop"))
    }
}
