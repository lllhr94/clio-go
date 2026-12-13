// swift-tools-version: 6.0
// The iPhone side: embedded Tailscale, the brain connection and the UI.
// The device build links libtailscale_ios.a from the app target (see
// ios/project.yml and ios/scripts/wsl/build-libtailscale.sh).
import PackageDescription

let package = Package(
    name: "ClioKit",
    platforms: [.iOS("26.0")],
    products: [
        .library(name: "ClioUI", targets: ["ClioUI"]),
    ],
    dependencies: [
        .package(path: "../ClioCore"),
    ],
    targets: [
        .target(name: "CTailscale"),
        .target(
            name: "TailscaleKit",
            dependencies: ["CTailscale"],
            exclude: ["LICENSE", "UPSTREAM.md"]),
        .target(
            name: "ClioNet",
            dependencies: [.product(name: "ClioCore", package: "ClioCore"), "TailscaleKit"]),
        .target(
            name: "ClioUI",
            dependencies: [.product(name: "ClioCore", package: "ClioCore"), "ClioNet"],
            exclude: ["ThirdParty/UPSTREAM.md"]),
    ]
)
