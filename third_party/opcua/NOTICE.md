awcullen/opcua v1.5.0, MIT. Production server and ua packages. server/server.go adds ServeListener for an explicitly bound local socket and respects endpoint host. Minimum publishing interval 10 ms. Treat zero TimeoutHint as no explicit timeout in session.go. Optional SignAndEncrypt-only mode for endpoint descriptions and secure channels. Optional exact DER client leaf pin in addition to certificate validation and RSA type check.
FrameSource for read-only scalar nodes, source-clock sampling and subscription wakeups, typed notification draining.
Batched encoding for DataChangeNotification using the standard DataValue encoder.

Windows frame and subscription timestamps use the precise system UTC clock.

1024-frame history, persistent overflow indicators in monitored-item queues and ordered subscription traversal with rotation when a publish is capped.

Frame subscriptions share bounded Publish capacity across channels and drain up to three queued requests per wake when notifications remain.
