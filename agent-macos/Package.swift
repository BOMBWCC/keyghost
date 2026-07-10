// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "KeyGhostAgent",
    platforms: [.macOS(.v13)],
    products: [
        .executable(name: "keyghost-agent", targets: ["KeyGhostAgent"])
    ],
    targets: [
        .executableTarget(name: "KeyGhostAgent")
    ]
)

