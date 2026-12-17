import SwiftUI

struct SummarizePassages: View {
    let question: String
    let sources: [FeedItem]
    @State private var review = false

    var body: some View {
        Button("Summarize locally…") { review = true }
            .buttonStyle(TextActionButtonStyle())
            .sheet(isPresented: $review) {
                AnswerReview(question: question, sources: sources)
            }
    }
}

private struct AnswerReview: View {
    let question: String
    let sources: [FeedItem]
    @Environment(\.dismiss) private var dismiss
    @State private var running = false
    @State private var answer: String?
    @State private var failed = false
    @State private var selected: FeedItem?
    @State private var opening: FeedItem?
    @State private var changed = false
    @EnvironmentObject private var model: AppModel

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                Text("Local summary").font(Theme.bold(20))
                Spacer()
                Button("Done") { dismiss() }.keyboardShortcut(.cancelAction)
            }
            Text(verbatim: question).font(Theme.bold(16))
            if let answer {
                Text("Generated summary. Check the numbered passages for accuracy.")
                    .foregroundColor(Theme.muted)
                ScrollView { Text(verbatim: answer).textSelection(.enabled) }.frame(maxHeight: 140)
            } else {
                Text("Requires a model server you run and trust on this Mac. It will receive the question and excerpts below. A server could retain or forward them.")
                Text(verbatim: LocalAnswer.endpoint.absoluteString).font(.system(.body, design: .monospaced))
                if failed { Text("No usable summary returned. Read the sources below or retry.") }
                Button(running ? "Summarizing…" : "Send to local model") { running = true }
                    .disabled(running || changed)
            }
            if changed { Text("Couldn’t reopen that source. Close this window and run the question again.") }
            ScrollView {
                VStack(alignment: .leading, spacing: 14) {
                    ForEach(Array(sources.enumerated()), id: \.element.id) { index, item in
                        Button { opening = item } label: {
                            Text("[\(index + 1)] \(item.site) / \(item.title.isEmpty ? "Untitled post" : item.title)")
                        }.disabled(opening != nil)
                        Text(verbatim: item.summary).textSelection(.enabled)
                    }
                }.frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .padding(24).frame(width: 600, height: 520)
        .task(id: running) {
            guard running else { return }
            failed = false
            do {
                answer = try await LocalAnswer.generate(question: question, passages: sources.map(\.summary))
            } catch { failed = true }
            running = false
        }
        .task(id: opening) {
            guard let opening else { return }
            do { selected = try await API.shared.searchPost(opening) }
            catch { changed = true }
            self.opening = nil
        }
        .sheet(item: $selected) { FeedPostReader(item: $0).environmentObject(model) }
    }
}
