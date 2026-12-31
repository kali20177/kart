import AppKit
import Vision

guard CommandLine.arguments.count >= 2 else { print("usage: ocr IMAGE"); exit(2) }
guard let image = NSImage(contentsOfFile: CommandLine.arguments[1]),
      let cg = image.cgImage(forProposedRect: nil, context: nil, hints: nil) else {
    print("cannot load image"); exit(2)
}
let request = VNRecognizeTextRequest()
request.recognitionLevel = .accurate
request.recognitionLanguages = ["zh-Hans", "en-US"]
request.usesLanguageCorrection = false
let handler = VNImageRequestHandler(cgImage: cg, options: [:])
try handler.perform([request])
for observation in request.results ?? [] {
    if let candidate = observation.topCandidates(1).first { print(candidate.string) }
}
