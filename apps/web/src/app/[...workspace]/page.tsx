import { Suspense, type ReactNode } from "react";
import { redirect } from "next/navigation";
import { getWorkspaceSectionFromURL } from "@/lib/workspace-navigation";

async function WorkspaceRedirect({
  params,
}: {
  params: Promise<{ workspace: string[] }>;
}): Promise<ReactNode> {
  const { workspace } = await params;
  const pathname = `/${workspace.join("/")}`;
  const section = getWorkspaceSectionFromURL(pathname, "");
  redirect(section ? `/?section=${section}` : "/");
  return null;
}

export default function WorkspaceRoute({
  params,
}: {
  params: Promise<{ workspace: string[] }>;
}) {
  return (
    <Suspense fallback={null}>
      <WorkspaceRedirect params={params} />
    </Suspense>
  );
}
