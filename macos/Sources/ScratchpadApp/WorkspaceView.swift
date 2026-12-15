import SwiftUI

enum WorkspacePage: Hashable {
    case general, connection
}

struct WorkspaceView: View {
    @EnvironmentObject private var model: AppModel

    var body: some View {
        TabView(selection: $model.workspacePage) {
            GeneralPage()
                .tabItem { Label("Service", systemImage: "gearshape") }
                .tag(WorkspacePage.general)
            ConnectionPage()
                .tabItem { Label("Connection", systemImage: "key") }
                .tag(WorkspacePage.connection)
        }
        .onAppear { model.refresh() }
        .alert(
            "Scratchpad",
            isPresented: Binding(get: { model.errorMessage != nil }, set: { if !$0 { model.errorMessage = nil } })
        ) {
            Button("OK", role: .cancel) { model.errorMessage = nil }
        } message: {
            Text(model.errorMessage ?? "")
        }
    }
}
