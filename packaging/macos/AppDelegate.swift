import AppKit
import WebKit

final class AppDelegate: NSObject, NSApplicationDelegate {
    private var backend: Process?
    private var window: NSWindow?

    func applicationDidFinishLaunching(_ notification: Notification) {
        let resources = Bundle.main.resourceURL!
        let executableDirectory = Bundle.main.executableURL!.deletingLastPathComponent()
        let supportRoot = try! FileManager.default.url(
            for: .applicationSupportDirectory,
            in: .userDomainMask,
            appropriateFor: nil,
            create: true
        ).appendingPathComponent("ZhixingStockAnalysis", isDirectory: true)
        try? FileManager.default.createDirectory(at: supportRoot, withIntermediateDirectories: true)

        let process = Process()
        process.executableURL = executableDirectory.appendingPathComponent("stock-analysis-backend")
        process.arguments = [
            "-addr", "127.0.0.1:8765",
            "-db", supportRoot.appendingPathComponent("app.db").path,
            "-migrations", resources.appendingPathComponent("migrations").path,
            "-python", "/usr/bin/python3",
            "-sidecar", resources.appendingPathComponent("analysis/sidecar.py").path,
            "-frontend-dir", resources.appendingPathComponent("frontend").path,
            "-no-demo"
        ]
        process.standardOutput = Pipe()
        process.standardError = Pipe()
        try? process.run()
        backend = process

        let webView = WKWebView(frame: .zero)
        let window = NSWindow(
            contentRect: NSRect(x: 0, y: 0, width: 1440, height: 900),
            styleMask: [.titled, .closable, .miniaturizable, .resizable],
            backing: .buffered,
            defer: false
        )
        window.title = "知行股析"
        window.minSize = NSSize(width: 1180, height: 720)
        window.center()
        window.contentView = webView
        window.makeKeyAndOrderFront(nil)
        self.window = window

        DispatchQueue.main.asyncAfter(deadline: .now() + 0.5) {
            webView.load(URLRequest(url: URL(string: "http://127.0.0.1:8765/")!))
        }
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { true }

    func applicationWillTerminate(_ notification: Notification) {
        backend?.terminate()
    }
}

let application = NSApplication.shared
let delegate = AppDelegate()
application.delegate = delegate
application.setActivationPolicy(.regular)
application.run()
