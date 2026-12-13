@preconcurrency import AVFoundation
import ClioCore
import ClioNet
import SwiftUI
import UIKit

/// Scan the QR code shown on the primary node, join the tailnet, pair.
struct PairingView: View {
    let model: AppModel
    @State private var status: String?
    @State private var busy = false
    @State private var pasting = false
    @State private var pasted = ""
    @State private var scannerPaused = false

    var body: some View {
        VStack(spacing: 0) {
            VStack(alignment: .leading, spacing: 8) {
                Text("连上家里的大脑")
                    .font(.system(size: 23, design: .serif))
                    .foregroundStyle(Color.clioProse)
                Text("在主节点上打开配对页，用手机扫它显示的二维码。手机会加入你自己的私网，再向大脑领一个设备令牌。")
                    .font(.system(size: 14))
                    .foregroundStyle(Color.clioSecondary)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20)
            .padding(.top, 24)

            QRScannerView(paused: scannerPaused || busy) { code in handle(code) }
                .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
                .overlay(RoundedRectangle(cornerRadius: 24, style: .continuous).stroke(Color(uiColor: Palette.hairline)))
                .aspectRatio(1, contentMode: .fit)
                .padding(20)

            if let status {
                HStack(alignment: .firstTextBaseline, spacing: 8) {
                    if busy { ProgressView().controlSize(.small) }
                    Text(status).font(.system(size: 14)).foregroundStyle(Color.clioUI)
                }
                .padding(.horizontal, 20)
                .frame(maxWidth: .infinity, alignment: .leading)
            }

            Spacer()

            Button("粘贴配对码") { pasting = true }
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(Color.clioSecondary)
                .padding(.bottom, 12)
                .disabled(busy)

            if model.runtime.forgetsPairingOnQuit {
                Text("这一版还没把配对存进钥匙串，App 完全退出后要重新扫码。")
                    .font(.system(size: 12)).foregroundStyle(Color.clioMuted)
                    .padding(.horizontal, 20).padding(.bottom, 16)
                    .multilineTextAlignment(.center)
            }
        }
        .background(Color.clioCanvas)
        .sheet(isPresented: $pasting) {
            NavigationStack {
                TextEditor(text: $pasted)
                    .font(.system(size: 13, design: .monospaced))
                    .padding()
                    .navigationTitle("粘贴配对码")
                    .navigationBarTitleDisplayMode(.inline)
                    .toolbar {
                        ToolbarItem(placement: .cancellationAction) { Button("取消") { pasting = false } }
                        ToolbarItem(placement: .confirmationAction) {
                            Button("配对") {
                                pasting = false
                                handle(pasted)
                            }
                        }
                    }
            }
            .presentationDetents([.medium])
        }
    }

    private func handle(_ text: String) {
        guard !busy else { return }
        let payload: PairingPayload
        do {
            payload = try PairingPayload.parse(text)
        } catch let e as PlainWordsError {
            status = e.plainWords
            return
        } catch {
            status = "这不是 Clio 的配对码"
            return
        }
        busy = true
        Haptics.light()
        Task {
            do {
                try await model.runtime.pair(payload, deviceName: UIDevice.current.name) { step in
                    status = step == .joiningNetwork ? "正在加入私网…" : "正在向大脑配对…"
                }
                status = nil
            } catch let e as PlainWordsError {
                status = e.plainWords
            } catch {
                status = "配对失败：\(error.localizedDescription)"
            }
            busy = false
        }
    }
}

/// Camera preview that reports the first QR code it reads.
struct QRScannerView: UIViewControllerRepresentable {
    var paused: Bool
    var onCode: (String) -> Void

    func makeUIViewController(context: Context) -> ScannerViewController {
        let vc = ScannerViewController()
        vc.onCode = onCode
        return vc
    }

    func updateUIViewController(_ vc: ScannerViewController, context: Context) {
        vc.onCode = onCode
        vc.setPaused(paused)
    }
}

final class ScannerViewController: UIViewController, @preconcurrency AVCaptureMetadataOutputObjectsDelegate {
    var onCode: ((String) -> Void)?
    private let session = AVCaptureSession()
    private var preview: AVCaptureVideoPreviewLayer?
    private let message = UILabel()
    private var lastCode: String?
    private var lastCodeAt = Date.distantPast
    private var paused = false

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = Palette.sunk
        message.font = Fonts.ui(14)
        message.textColor = Palette.textSecondary
        message.numberOfLines = 0
        message.textAlignment = .center
        message.translatesAutoresizingMaskIntoConstraints = false
        view.addSubview(message)
        NSLayoutConstraint.activate([
            message.centerXAnchor.constraint(equalTo: view.centerXAnchor),
            message.centerYAnchor.constraint(equalTo: view.centerYAnchor),
            message.leadingAnchor.constraint(greaterThanOrEqualTo: view.leadingAnchor, constant: 24),
        ])
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized: configure()
        case .notDetermined:
            AVCaptureDevice.requestAccess(for: .video) { granted in
                DispatchQueue.main.async { granted ? self.configure() : self.showDenied() }
            }
        default: showDenied()
        }
    }

    private func showDenied() {
        message.text = "没有相机权限。到「设置 › Clio」里打开相机，或者用下面的「粘贴配对码」。"
    }

    private func configure() {
        guard let device = AVCaptureDevice.default(for: .video),
              let input = try? AVCaptureDeviceInput(device: device), session.canAddInput(input)
        else {
            message.text = "这台设备没有可用的相机，用「粘贴配对码」。"
            return
        }
        session.addInput(input)
        let output = AVCaptureMetadataOutput()
        guard session.canAddOutput(output) else { return }
        session.addOutput(output)
        output.setMetadataObjectsDelegate(self, queue: .main)
        output.metadataObjectTypes = [.qr]
        let layer = AVCaptureVideoPreviewLayer(session: session)
        layer.videoGravity = .resizeAspectFill
        view.layer.insertSublayer(layer, at: 0)
        preview = layer
        start()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        preview?.frame = view.bounds
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        stop()
    }

    func setPaused(_ p: Bool) {
        guard p != paused else { return }
        paused = p
        p ? stop() : start()
    }

    private func start() {
        guard preview != nil, !paused else { return }
        let s = session
        DispatchQueue.global(qos: .userInitiated).async { if !s.isRunning { s.startRunning() } }
    }

    private func stop() {
        let s = session
        DispatchQueue.global(qos: .userInitiated).async { if s.isRunning { s.stopRunning() } }
    }

    func metadataOutput(_ output: AVCaptureMetadataOutput, didOutput objects: [AVMetadataObject], from connection: AVCaptureConnection) {
        guard !paused, let code = (objects.first as? AVMetadataMachineReadableCodeObject)?.stringValue else { return }
        // The same code is reported many times a second; act once per 3 seconds.
        if code == lastCode, Date().timeIntervalSince(lastCodeAt) < 3 { return }
        lastCode = code
        lastCodeAt = Date()
        onCode?(code)
    }
}
