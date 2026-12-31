package design.halleluja.knightloader.watch

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import java.net.Inet4Address

/**
 * The phone's private IPv4 address on its Wi-Fi or cable. Every network is
 * looked at, since the active one is a VPN's while one is on.
 */
@Suppress("DEPRECATION")
fun lanAddress(context: Context): String? {
  val manager = context.getSystemService(ConnectivityManager::class.java)
  for (network in manager.allNetworks) {
    val can = manager.getNetworkCapabilities(network) ?: continue
    val local = can.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) || can.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
    if (!local || can.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) continue
    val links = manager.getLinkProperties(network)?.linkAddresses ?: continue
    val address = links.map { it.address }.firstOrNull { it is Inet4Address && it.isSiteLocalAddress }
    if (address != null) return address.hostAddress
  }
  return null
}
