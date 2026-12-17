// swift-tools-version: 5.10
import PackageDescription

let package = Package(
    name: "CroptopMobileCore",
    platforms: [.iOS(.v17), .macOS(.v13)],
    products: [.library(name: "CroptopMobileCore", targets: ["CroptopMobileCore"])],
    targets: [
        .target(name: "CroptopMLKEM", path: "MLKEM", sources: ["Encapsulation.c"],
                cSettings: [.headerSearchPath("mlkem")]),
        .target(name: "CroptopMobileCore", dependencies: ["CroptopMLKEM"], path: "Core", resources: [.process("Resources")]),
        .testTarget(name: "CroptopMobileCoreTests", dependencies: ["CroptopMobileCore"], path: "Tests")
    ]
)
