// Scenario: what keeps a connection alive and the ways it ends.
ARCHMAP.scenarios.push({
  id: "life",
  title: "Life of a connection",
  lead: "The connection from the “TCP through TUN” scenario is open and working. What holds it and how it ends.",
  config: [
    "same as in the “TCP through TUN” scenario",
    "outbounds: proxy = urltest, interrupt_exist_connections: true"
  ],
  passTitle: "Connection state",
  fields: ["State", "Send", "Receive", "Who knows about the connection"],
  steps: [
    {
      node: "conn.manager",
      title: "Who knows about the connection",
      text: [
        "An open connection has four holders. The TUN stack keeps the flow in its table. The connection manager keeps the socket opened to the node's server in its list. The tracker keeps a record for the connections screen. The group holds a reference so that it can close the connection when the node changes."
      ],
      src: ["core:route/conn.go#TrackConn", "core:route/route.go#registerInterrupt"],
      set: { "State": "open", "Send": "running", "Receive": "running", "Who knows about the connection": "stack, manager, tracker, group" }
    },
    {
      node: "conn.copy",
      title: "Two loops",
      text: [
        "Two independent loops relay the data. Each reads from one side and writes to the other until a read returns end of stream or an error. The tracker counts the bytes that pass through its wrapper."
      ],
      src: ["core:route/conn.go#connectionCopy"]
    },
    {
      node: "world.app",
      title: "The app has finished sending",
      text: [
        "The browser sent its request and closed its side for writing. The stack reports this as end of stream."
      ],
      wire: [["IP", "172.19.0.1 → 93.184.215.14"], ["TCP", "FIN"]]
    },
    {
      node: "conn.copy",
      title: "The connection is half-closed",
      text: [
        "The send loop finished without an error. The manager does not tear the connection down. It closes only the write half toward the server, if the outgoing connection supports that: the server learns that the request is complete and can send the rest of the reply. The receive loop keeps running.",
        "Our insert: a group that distributes connections learns that the client has finished sending and does not count the close that follows as a node failure."
      ],
      src: ["core:route/conn.go#finishConnectionCopy", "core:route/conn_halfclose_lx.go"],
      set: { "Send": "closed", "State": "half-closed" },
      lx: "part"
    },
    {
      node: "net.site",
      title: "The server has finished the reply",
      text: [
        "The server sent the rest of the reply and closed the connection. The receive loop gets end of stream."
      ],
      set: { "Receive": "closed" }
    },
    {
      node: "conn.manager",
      title: "Close",
      text: [
        "The second loop has finished. The chain of close handlers that all the layers assembled along the way is called, then both sides are closed."
      ],
      src: ["core:route/conn.go#finishConnectionCopy"],
      set: { "State": "closed" }
    },
    {
      node: "route.trackers",
      title: "Everyone releases the connection",
      text: [
        "The group detaches the connection. The tracker removes the record from the list of live connections. The socket to the server leaves the manager's list as it closes. The stack deletes the flow from its table."
      ],
      src: ["core:route/route.go#registerInterrupt", "core:common/trafficcontrol/tracker.go#Close", "core:route/conn.go#trackedConn"],
      set: { "Who knows about the connection": "no one" }
    },
    {
      node: "conn.copy",
      title: "Another ending: an error",
      text: [
        "If a read or a write returned an error (the network went away, the server reset the connection), the connection does not stay half-closed. Both sides are closed at once, and the app gets a close or a reset."
      ],
      src: ["core:route/conn.go#finishConnectionCopy"]
    },
    {
      node: "conn.copy",
      title: "Another ending: half-closed and silent",
      text: [
        "One side finished, and the other neither sends data nor closes. Without a limit such a connection would hold its sockets and buffers until the core stops. When a connection becomes half-closed, our insert starts a timer: if no byte passes in either direction for 2 minutes, both sides are closed."
      ],
      src: ["core:route/conn_halfclose_idle_lx.go#lxHalfCloseArm", "core:route/conn.go#finishConnectionCopy"],
      lx: true
    },
    {
      node: "group.interrupt",
      title: "Another ending: the group changed the node",
      text: [
        "The tests showed that another node is better, and the group switched. The config has interrupt_exist_connections enabled, so the group closes all attached connections. The apps reconnect, and the new connections go through the new node."
      ],
      src: ["core:protocol/group/urltest.go#URLTest", "core:route/route.go#registerInterrupt"]
    },
    {
      node: "platform.netmon",
      title: "Another ending: the network changed",
      text: [
        "The phone moved from Wi-Fi to the mobile network. On Android Kotlin learns about this and tells the core. The network manager closes all sockets opened by the default dialer and notifies the components: endpoints and outbounds reset their transports, the TUN stack resets its flow table, groups test their nodes. A little later the app asks for one more reset of its own."
      ],
      src: ["kt:DefaultNetworkMonitor.kt#DefaultNetworkMonitor", "kt:DefaultNetworkMonitor.kt#maybeResetOnSwitch", "core:route/network.go#ResetNetwork"]
    },
    {
      node: "conn.packet",
      title: "Another ending: UDP went silent",
      text: [
        "A packet connection has no end of stream. It stays open while packets flow and closes on the idle timeout."
      ],
      src: ["core:route/splice.go#packetTimeout"]
    },
    {
      node: "frame.lifecycle",
      title: "Another ending: the core stops",
      text: [
        "On a stop or a config replacement the components close in the reverse of the start order: first the services and inbounds, then the endpoints and outbounds, then the router. After them the connection manager closes all sockets left in its list.",
        "Our insert runs before that: it stops the periodic tests and tells the endpoints to release their UDP sockets at once, so that the stop does not wait for them one by one."
      ],
      src: ["core:route/conn.go#CloseAll", "core:adapter/lifecycle.go#Scope", "core:box.go#Close", "core:route/reachability_common_lx.go#QuiesceForShutdown"],
      lx: "part"
    }
  ]
});
