package top.crop.mobile

import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.Proxy
import java.net.URL

/** Disposable Go integration harness. Only a code and PEM digest may leave this process. */
fun main() {
    val link = requireNotNull(Regex("""(http://127\.0\.0\.1:[0-9]{1,5})/#pair=([\w-]{43})\.([\w-]{43})""").matchEntire(readln()))
    val (origin, id, token) = link.destructured
    fun request(action: String, body: JSONObject?): JSONObject {
        val connection = URL("$origin/v0/mobile/pairings/$id$action").openConnection(Proxy.NO_PROXY) as HttpURLConnection
        try {
            connection.instanceFollowRedirects = false
            connection.useCaches = false
            connection.setRequestProperty("X-Croptop-Pairing", token)
            if (body != null) {
                connection.doOutput = true
                connection.setRequestProperty("Content-Type", "application/json")
                connection.outputStream.use { it.write(body.toString().toByteArray()) }
            }
            require(connection.responseCode == 200)
            return JSONObject(connection.inputStream.bufferedReader().use { it.readText() })
        } finally {
            connection.disconnect()
        }
    }
    val pem = HybridPairing().claim(origin, id, ::request).use { pending ->
        println(pending.details.confirmationCode)
        require(readln() == "confirmed")
        pending.consumeConfirmed()
    }
    println(Protocol.sha256(pem.toByteArray()))
}
