import { Call } from "@wailsio/runtime";

const prefix = "github.com/jdbnet/reframe/cmd/reframe.Dialogs.";

export async function nativePick(method: "OpenFile" | "OpenFolder" | "PickDirectory"): Promise<string | null> {
  try {
    const path = await Call.ByName(prefix + method);
    return typeof path === "string" && path !== "" ? path : null;
  } catch {
    return null;
  }
}
