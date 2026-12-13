// swift-tools-version: 6.0
// ClioCore is Foundation-only so its tests also run with Linux Swift in WSL.
import PackageDescription

let package = Package(
    name: "ClioCore",
    platforms: [.iOS("26.0"), .macOS(.v15)],
    products: [
        .library(name: "ClioCore", targets: ["ClioCore"]),
    ],
    targets: [
        .target(name: "ClioCore"),
        .testTarget(name: "ClioCoreTests", dependencies: ["ClioCore"]),
    ]
)
