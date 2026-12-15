import { redirect } from "next/navigation";
import { getWorkspaceSectionFromURL } from "@/lib/workspace-navigation";

export default async function WorkspaceRoute({
  params,
}: {
  params: Promise<{ workspace: string[] }>;
}) {
  const { workspace } = await params;
  const pathname = `/${workspace.join("/")}`;
  const section = getWorkspaceSectionFromURL(pathname, "");
  redirect(section ? `/?section=${section}` : "/");
}
