import AVFoundation
import SwiftUI

private enum PairTab: String, CaseIterable, Identifiable {
    case manual
    case scan

    var id: String { rawValue }
    func localizedTitle(_ l10n: CoveL10n) -> String {
        switch self {
        case .manual: l10n.t("pair.tabManual")
        case .scan: l10n.t("pair.tabScan")
        }
    }
}

/// LAN host pairing sheet supporting both direct IP + 8-char code entry and live
/// camera QR scanning (`cove://pair?host=...&code=...`).
public struct QRPairingSheet: View {
    @Bindable var store: CoveStore
    @Environment(\.dismiss) private var dismiss
    @Environment(\.covePalette) private var pal
    @Environment(\.coveL10n) private var l10n

    @State private var mode: PairTab = .manual
    @State private var hostInput: String = ""
    @State private var codeInput: String = ""
    @State private var scanDown = false

    public init(store: CoveStore) {
        self.store = store
    }

    public var body: some View {
        VStack(alignment: .leading, spacing: 15) {
            HStack {
                Text(l10n.t("pair.title"))
                    .font(.system(size: 17.5, weight: .bold))
                    .foregroundStyle(pal.text)
                Spacer()
                Button { dismiss() } label: {
                    Image(systemName: "xmark")
                        .font(.system(size: 13, weight: .bold))
                        .foregroundStyle(pal.textSecondary)
                        .frame(width: 30, height: 30)
                        .background(Circle().fill(pal.surfaceMuted))
                }
                .buttonStyle(.plain)
            }

            CoveSegmented(options: PairTab.allCases, selection: $mode) { $0.localizedTitle(l10n) }

            if mode == .manual {
                manualForm
            } else {
                scannerView
            }

            if let err = store.pairingErrorMessage {
                HStack(spacing: 6) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.system(size: 12))
                    Text(err)
                        .font(.system(size: 12))
                }
                .foregroundStyle(pal.danger)
                .padding(.horizontal, 12)
                .padding(.vertical, 9)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(
                    RoundedRectangle(cornerRadius: 11, style: .continuous)
                        .fill(pal.dangerBg)
                )
            }

            Spacer(minLength: 4)

            if mode == .manual {
                CovePrimaryButton(store.isPairingInProgress ? l10n.t("pair.pairing") : l10n.t("pair.connect"), minHeight: 48) {
                    let h = hostInput
                    let c = codeInput
                    Task {
                        await store.pairWithLANHost(rawHost: h, code: c)
                    }
                }
                .disabled(store.isPairingInProgress || hostInput.trimmingCharacters(in: .whitespaces).isEmpty || codeInput.trimmingCharacters(in: .whitespaces).isEmpty)
                .opacity((store.isPairingInProgress || hostInput.trimmingCharacters(in: .whitespaces).isEmpty || codeInput.trimmingCharacters(in: .whitespaces).isEmpty) ? 0.45 : 1)
            }
        }
        .padding(.horizontal, 18)
        .padding(.top, 20)
        .padding(.bottom, 16)
        .background(pal.surface.ignoresSafeArea())
        .onAppear {
            store.pairingErrorMessage = nil
        }
    }

    private var manualForm: some View {
        VStack(alignment: .leading, spacing: 12) {
            VStack(alignment: .leading, spacing: 6) {
                Text(l10n.t("pair.hostLabel"))
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundStyle(pal.textMuted)
                TextField("http://192.168.1.10:8420", text: $hostInput)
                    .font(.system(size: 13.5, design: .monospaced))
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .keyboardType(.URL)
                    .foregroundStyle(pal.text)
                    .padding(.horizontal, 13)
                    .frame(height: 44)
                    .background(
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .fill(pal.background)
                            .overlay(
                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                    .strokeBorder(pal.border, lineWidth: 1)
                            )
                    )
            }

            VStack(alignment: .leading, spacing: 6) {
                Text(l10n.t("pair.codeLabel"))
                    .font(.system(size: 11.5, weight: .semibold))
                    .foregroundStyle(pal.textMuted)
                TextField(l10n.t("pair.codePlaceholder"), text: $codeInput)
                    .font(.system(size: 14, weight: .semibold, design: .monospaced))
                    .textInputAutocapitalization(.characters)
                    .autocorrectionDisabled()
                    .foregroundStyle(pal.text)
                    .padding(.horizontal, 13)
                    .frame(height: 44)
                    .background(
                        RoundedRectangle(cornerRadius: 12, style: .continuous)
                            .fill(pal.background)
                            .overlay(
                                RoundedRectangle(cornerRadius: 12, style: .continuous)
                                    .strokeBorder(pal.border, lineWidth: 1)
                            )
                    )
            }

            Text(l10n.t("pair.manualHint"))
                .font(.system(size: 11.5))
                .foregroundStyle(pal.textMuted)
                .lineSpacing(3)
        }
    }

    private var scannerView: some View {
        VStack(spacing: 12) {
            ZStack {
                #if targetEnvironment(simulator)
                RoundedRectangle(cornerRadius: 22, style: .continuous)
                    .fill(
                        RadialGradient(
                            colors: [Color(hex: 0x1D212B), Color(hex: 0x0B0D12)],
                            center: .center,
                            startRadius: 10,
                            endRadius: 140
                        )
                    )
                VStack(spacing: 6) {
                    Image(systemName: "camera.viewfinder")
                        .font(.system(size: 28, weight: .light))
                        .foregroundStyle(.white.opacity(0.6))
                    Text(l10n.t("pair.simNoCamera"))
                        .font(.system(size: 11.5))
                        .foregroundStyle(.white.opacity(0.75))
                }
                #else
                LiveCameraQRScanner { payload in
                    Task {
                        await store.pairHost(qrPayload: payload)
                    }
                }
                .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
                #endif

                RoundedRectangle(cornerRadius: 16, style: .continuous)
                    .strokeBorder(.white.opacity(0.35), style: StrokeStyle(lineWidth: 2, dash: [24, 128]))
                    .padding(18)

                Rectangle()
                    .fill(
                        LinearGradient(
                            colors: [.clear, Color(hex: 0x34D399), .clear],
                            startPoint: .leading,
                            endPoint: .trailing
                        )
                    )
                    .frame(height: 2)
                    .shadow(color: Color(hex: 0x34D399), radius: 6)
                    .padding(.horizontal, 26)
                    .offset(y: scanDown ? 72 : -72)
                    .onAppear {
                        withAnimation(.easeInOut(duration: 2.2).repeatForever(autoreverses: true)) {
                            scanDown = true
                        }
                    }
            }
            .frame(maxWidth: .infinity)
            .frame(height: 220)

            Text(l10n.t("pair.scanHint"))
                .font(.system(size: 11.5))
                .foregroundStyle(pal.textMuted)
                .multilineTextAlignment(.center)
        }
    }
}

#if !targetEnvironment(simulator)
private struct LiveCameraQRScanner: UIViewControllerRepresentable {
    let onScanned: (String) -> Void

    func makeUIViewController(context: Context) -> ScannerVC {
        let vc = ScannerVC()
        vc.onScanned = onScanned
        return vc
    }

    func updateUIViewController(_ uiViewController: ScannerVC, context: Context) {}

    final class ScannerVC: UIViewController, @preconcurrency AVCaptureMetadataOutputObjectsDelegate {
        var onScanned: ((String) -> Void)?
        private let session = AVCaptureSession()
        private var previewLayer: AVCaptureVideoPreviewLayer?
        private var didEmit = false

        override func viewDidLoad() {
            super.viewDidLoad()
            view.backgroundColor = .black
            guard let device = AVCaptureDevice.default(for: .video),
                  let input = try? AVCaptureDeviceInput(device: device),
                  session.canAddInput(input) else { return }
            session.addInput(input)

            let output = AVCaptureMetadataOutput()
            guard session.canAddOutput(output) else { return }
            session.addOutput(output)
            output.setMetadataObjectsDelegate(self, queue: .main)
            output.metadataObjectTypes = [.qr]

            let preview = AVCaptureVideoPreviewLayer(session: session)
            preview.videoGravity = .resizeAspectFill
            preview.frame = view.bounds
            view.layer.addSublayer(preview)
            previewLayer = preview

            session.startRunning()
        }

        override func viewDidLayoutSubviews() {
            super.viewDidLayoutSubviews()
            previewLayer?.frame = view.bounds
        }

        override func viewWillDisappear(_ animated: Bool) {
            super.viewWillDisappear(animated)
            session.stopRunning()
        }

        func metadataOutput(
            _ output: AVCaptureMetadataOutput,
            didOutput metadataObjects: [AVMetadataObject],
            from connection: AVCaptureConnection
        ) {
            guard !didEmit,
                  let obj = metadataObjects.first as? AVMetadataMachineReadableCodeObject,
                  let raw = obj.stringValue,
                  raw.hasPrefix("cove://pair") else { return }
            didEmit = true
            CoveHaptics.notify(.success)
            onScanned?(raw)
        }
    }
}
#endif
