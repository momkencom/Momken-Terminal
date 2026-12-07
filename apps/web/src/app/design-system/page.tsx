"use client";

import { useState } from "react";
import { useTheme } from "next-themes";
import { shouldShowSunIcon, useHydrated } from "@/lib/theme-hydration";
import {
  Activity,
  ArrowUpRight,
  Check,
  ChevronDown,
  Command,
  Folder,
  HardDrive,
  Search,
  Moon,
  Sun,
  Server,
  ShieldCheck,
  Wifi,
} from "lucide-react";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { ButtonGroup } from "@/components/ui/button-group";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty";
import {
  Field,
  FieldContent,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group";
import {
  Item,
  ItemContent,
  ItemDescription,
  ItemMedia,
  ItemTitle,
} from "@/components/ui/item";
import { Kbd } from "@/components/ui/kbd";
import {
  Progress,
  ProgressLabel,
  ProgressValue,
} from "@/components/ui/progress";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import { Skeleton } from "@/components/ui/skeleton";
import { Spinner } from "@/components/ui/spinner";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";

export default function DesignSystemPage() {
  const [density, setDensity] = useState<string[]>(["comfortable"]);
  const [showDetails, setShowDetails] = useState(false);
  const { resolvedTheme, setTheme } = useTheme();
  const themeMounted = useHydrated();
  const [notifications, setNotifications] = useState(true);

  return (
    <main
      lang="en"
      dir="ltr"
      className="min-h-svh bg-muted/30 p-4 text-foreground sm:p-8"
    >
      <div className="mx-auto flex max-w-7xl flex-col gap-8">
        <header className="flex flex-col gap-4 border-b pb-6 sm:flex-row sm:items-end sm:justify-between">
          <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-2">
              <Badge variant="secondary">Momken Terminal</Badge>
              <Badge variant="outline">shadcn/ui · base-nova</Badge>
              <Badge variant="outline">Base UI</Badge>
              <Badge variant="outline">Tailwind v4</Badge>
            </div>
            <div className="space-y-1">
              <h1 className="text-3xl font-semibold tracking-tight">
                Interface system
              </h1>
              <p className="max-w-2xl text-sm leading-6 text-muted-foreground">
                A consistent operator workspace built from official shadcn/ui
                primitives, semantic tokens and accessible compositions.
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <Button
              variant="outline"
              size="icon"
              aria-label="Toggle theme"
              onClick={() =>
                setTheme(resolvedTheme === "dark" ? "light" : "dark")
              }
            >
              {shouldShowSunIcon(themeMounted, resolvedTheme) ? <Sun /> : <Moon />}
            </Button>
            <Button>
              <Command data-icon="inline-start" />
              Component guidelines <ArrowUpRight data-icon="inline-end" />
            </Button>
          </div>
        </header>

        <section className="space-y-4">
          <div>
            <p className="text-xs font-medium uppercase tracking-widest text-muted-foreground">
              01 / Foundations
            </p>
            <h2 className="text-xl font-semibold">Semantic surfaces</h2>
            <p className="text-sm text-muted-foreground">
              Components consume semantic foreground and background tokens.
            </p>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            {[
              ["Background", "bg-background", "text-foreground"],
              ["Card", "bg-card", "text-card-foreground"],
              ["Popover", "bg-popover", "text-popover-foreground"],
              ["Primary", "bg-primary", "text-primary-foreground"],
              ["Secondary", "bg-secondary", "text-secondary-foreground"],
              ["Muted", "bg-muted", "text-muted-foreground"],
              ["Accent", "bg-accent", "text-accent-foreground"],
              ["Destructive", "bg-destructive", "text-white"],
            ].map(([name, surface, foreground]) => (
              <div
                key={name}
                className={
                  surface +
                  " " +
                  foreground +
                  " flex min-h-24 flex-col justify-between rounded-xl border p-4"
                }
              >
                <span className="text-sm font-medium">{name}</span>
                <span className="font-mono text-xs opacity-70">
                  {surface} / {foreground}
                </span>
                <span className="text-2xl font-semibold">Aa 09</span>
              </div>
            ))}
          </div>
          <div className="grid gap-3 md:grid-cols-3">
            <Card className="shadow-none">
              <CardHeader>
                <CardDescription>Typography</CardDescription>
                <CardTitle>IBM Plex Sans Arabic</CardTitle>
              </CardHeader>
              <CardContent className="text-sm text-muted-foreground">
                Interface labels, readable Arabic and Latin text; monospace for
                paths and terminal output.
              </CardContent>
            </Card>
            <Card className="shadow-none">
              <CardHeader>
                <CardDescription>Control height</CardDescription>
                <CardTitle>32 / 36 / 40 px</CardTitle>
              </CardHeader>
              <CardContent className="text-sm text-muted-foreground">
                Compact controls, comfortable touch targets and consistent
                alignment.
              </CardContent>
            </Card>
            <Card className="shadow-none">
              <CardHeader>
                <CardDescription>Radius</CardDescription>
                <CardTitle>8 / 12 / 16 px</CardTitle>
              </CardHeader>
              <CardContent className="text-sm text-muted-foreground">
                Use the configured radius scale and avoid one-off shapes.
              </CardContent>
            </Card>
          </div>
        </section>

        <Separator />

        <section className="space-y-4">
          <div>
            <p className="text-xs font-medium uppercase tracking-widest text-muted-foreground">
              02 / Actions
            </p>
            <h2 className="text-xl font-semibold">
              Buttons, menus and shortcuts
            </h2>
          </div>
          <Card className="shadow-none">
            <CardContent className="flex flex-wrap items-center gap-3 p-5">
              <Button>
                <Check data-icon="inline-start" />
                Save changes
              </Button>
              <Button variant="secondary">Secondary</Button>
              <Button variant="outline">Outline</Button>
              <Button variant="ghost">Ghost</Button>
              <Button variant="destructive">Revoke access</Button>
              <ButtonGroup>
                <Button variant="outline" size="icon">
                  <Search />
                </Button>
                <Button variant="outline" size="icon">
                  <ChevronDown />
                </Button>
              </ButtonGroup>
              <DropdownMenu>
                <DropdownMenuTrigger render={<Button variant="outline" />}>
                  More actions <ChevronDown data-icon="inline-end" />
                </DropdownMenuTrigger>
                <DropdownMenuContent align="start">
                  <DropdownMenuItem>Open device</DropdownMenuItem>
                  <DropdownMenuItem>Copy address</DropdownMenuItem>
                  <DropdownMenuItem variant="destructive">
                    Remove device
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
              <Tooltip>
                <TooltipTrigger
                  render={
                    <Button
                      variant="outline"
                      size="icon"
                      aria-label="Connection status"
                    />
                  }
                >
                  <Wifi />
                </TooltipTrigger>
                <TooltipContent>Connected to API</TooltipContent>
              </Tooltip>
              <Kbd>⌘</Kbd>
              <Kbd>K</Kbd>
              <Badge>Default</Badge>
              <Badge variant="secondary">Connected</Badge>
              <Badge variant="outline">Pending</Badge>
              <Badge variant="destructive">Failed</Badge>
            </CardContent>
          </Card>
        </section>

        <Separator />

        <section className="space-y-4">
          <div>
            <p className="text-xs font-medium uppercase tracking-widest text-muted-foreground">
              03 / Forms
            </p>
            <h2 className="text-xl font-semibold">Field compositions</h2>
            <p className="text-sm text-muted-foreground">
              Labels, helper text and validation stay attached to their
              controls.
            </p>
          </div>
          <Card className="shadow-none">
            <CardContent className="grid gap-6 p-5 md:grid-cols-2">
              <FieldGroup>
                <Field>
                  <FieldLabel htmlFor="ds-device">Device name</FieldLabel>
                  <Input id="ds-device" placeholder="production-node-01" />
                  <FieldDescription>
                    A unique label for the remote device.
                  </FieldDescription>
                </Field>
                <Field>
                  <FieldLabel htmlFor="ds-path">Working directory</FieldLabel>
                  <InputGroup>
                    <InputGroupAddon>
                      <Folder />
                    </InputGroupAddon>
                    <InputGroupInput
                      id="ds-path"
                      defaultValue="/home/operator/projects"
                      className="font-mono text-xs"
                    />
                  </InputGroup>
                </Field>
                <Field>
                  <FieldLabel htmlFor="ds-search">Search inventory</FieldLabel>
                  <InputGroup>
                    <InputGroupAddon>
                      <Search />
                    </InputGroupAddon>
                    <InputGroupInput
                      id="ds-search"
                      placeholder="Hostname, user or tag"
                    />
                    <InputGroupAddon align="inline-end">
                      <Kbd>⌘K</Kbd>
                    </InputGroupAddon>
                  </InputGroup>
                </Field>
              </FieldGroup>
              <FieldGroup>
                <Field>
                  <FieldLabel>Connection type</FieldLabel>
                  <Select defaultValue="agent">
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="ssh">Direct SSH</SelectItem>
                      <SelectItem value="agent">Outbound Agent</SelectItem>
                    </SelectContent>
                  </Select>
                </Field>
                <Field>
                  <FieldLabel htmlFor="ds-command">Command preview</FieldLabel>
                  <Textarea
                    id="ds-command"
                    defaultValue="git status --short"
                    className="min-h-20 font-mono text-xs"
                  />
                  <FieldDescription>
                    Commands are evaluated on the selected device.
                  </FieldDescription>
                </Field>
                <Field orientation="horizontal">
                  <Checkbox
                    checked={notifications}
                    onCheckedChange={(checked) =>
                      setNotifications(checked === true)
                    }
                  />
                  <FieldContent>
                    <FieldLabel>Enable notifications</FieldLabel>
                    <FieldDescription>
                      Receive device connection status updates.
                    </FieldDescription>
                  </FieldContent>
                </Field>
              </FieldGroup>
            </CardContent>
          </Card>
        </section>

        <Separator />

        <section className="space-y-4">
          <div>
            <p className="text-xs font-medium uppercase tracking-widest text-muted-foreground">
              04 / Data display
            </p>
            <h2 className="text-xl font-semibold">Inventory and list items</h2>
          </div>
          <Card className="gap-0 py-0 shadow-none">
            <CardHeader className="flex-row items-center justify-between border-b px-5 py-4">
              <div>
                <CardTitle>Devices</CardTitle>
                <CardDescription>
                  Structured inventory table composition.
                </CardDescription>
              </div>
              <Badge variant="secondary">3 devices</Badge>
            </CardHeader>
            <CardContent className="p-0">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead className="ps-5">Device</TableHead>
                    <TableHead>Connection</TableHead>
                    <TableHead>Status</TableHead>
                    <TableHead className="pe-5 text-end">Last seen</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  <TableRow>
                    <TableCell className="ps-5">
                      <div className="flex items-center gap-2">
                        <Server className="size-4 text-muted-foreground" />
                        api-node-01
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline">SSH</Badge>
                    </TableCell>
                    <TableCell>
                      <Badge variant="secondary">
                        <Wifi className="me-1 size-3" />
                        Online
                      </Badge>
                    </TableCell>
                    <TableCell className="pe-5 text-end font-mono text-xs text-muted-foreground">
                      Now
                    </TableCell>
                  </TableRow>
                  <TableRow>
                    <TableCell className="ps-5">
                      <div className="flex items-center gap-2">
                        <HardDrive className="size-4 text-muted-foreground" />
                        worker-arm64
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline">Agent</Badge>
                    </TableCell>
                    <TableCell>
                      <Badge variant="secondary">Online</Badge>
                    </TableCell>
                    <TableCell className="pe-5 text-end font-mono text-xs text-muted-foreground">
                      12s ago
                    </TableCell>
                  </TableRow>
                  <TableRow>
                    <TableCell className="ps-5">
                      <div className="flex items-center gap-2">
                        <Activity className="size-4 text-muted-foreground" />
                        staging-db
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline">SSH</Badge>
                    </TableCell>
                    <TableCell>
                      <Badge variant="outline">Offline</Badge>
                    </TableCell>
                    <TableCell className="pe-5 text-end font-mono text-xs text-muted-foreground">
                      —
                    </TableCell>
                  </TableRow>
                </TableBody>
              </Table>
            </CardContent>
          </Card>
          <Item variant="outline">
            <ItemMedia variant="icon">
              <ShieldCheck />
            </ItemMedia>
            <ItemContent>
              <ItemTitle>Encrypted credentials</ItemTitle>
              <ItemDescription>
                Credentials are encrypted before storage and never returned by
                list APIs.
              </ItemDescription>
            </ItemContent>
            <Badge variant="secondary">Protected</Badge>
          </Item>
        </section>

        <Separator />

        <section className="space-y-4">
          <div>
            <p className="text-xs font-medium uppercase tracking-widest text-muted-foreground">
              05 / States and interaction
            </p>
            <h2 className="text-xl font-semibold">
              Loading, empty, errors and disclosure
            </h2>
          </div>
          <Tabs defaultValue="empty" className="gap-4">
            <TabsList>
              <TabsTrigger value="empty">Empty</TabsTrigger>
              <TabsTrigger value="loading">Loading</TabsTrigger>
              <TabsTrigger value="error">Error</TabsTrigger>
            </TabsList>
            <TabsContent value="empty">
              <Card className="shadow-none">
                <CardContent className="p-4">
                  <Empty className="border border-dashed">
                    <EmptyHeader>
                      <EmptyMedia variant="icon">
                        <Folder />
                      </EmptyMedia>
                      <EmptyTitle>No files in this directory</EmptyTitle>
                      <EmptyDescription>
                        Upload a file or create a folder to get started.
                      </EmptyDescription>
                    </EmptyHeader>
                    <Button variant="outline">Create folder</Button>
                  </Empty>
                </CardContent>
              </Card>
            </TabsContent>
            <TabsContent value="loading">
              <Card className="space-y-3 p-5 shadow-none">
                <div className="flex items-center gap-2 text-sm text-muted-foreground">
                  <Spinner />
                  Loading device inventory…
                </div>
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
                <Skeleton className="h-10 w-full" />
              </Card>
            </TabsContent>
            <TabsContent value="error">
              <Alert variant="destructive">
                <ShieldCheck />
                <AlertTitle>Agent is not responding</AlertTitle>
                <AlertDescription>
                  Check that the device is online and the Agent process is
                  running.
                </AlertDescription>
              </Alert>
            </TabsContent>
          </Tabs>
          <Card className="shadow-none">
            <CardContent className="space-y-4 p-5">
              <div className="flex items-center justify-between">
                <span className="text-sm font-medium">
                  Agent setup progress
                </span>
                <Badge variant="secondary">75%</Badge>
              </div>
              <Progress value={75}>
                <ProgressLabel>Enrollment and verification</ProgressLabel>
                <ProgressValue />
              </Progress>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <ToggleGroup
                  value={density}
                  onValueChange={(value) => {
                    if (value) setDensity(value);
                  }}
                  variant="outline"
                  size="sm"
                >
                  <ToggleGroupItem value="compact">Compact</ToggleGroupItem>
                  <ToggleGroupItem value="comfortable">
                    Comfortable
                  </ToggleGroupItem>
                </ToggleGroup>
                <Collapsible
                  open={showDetails}
                  onOpenChange={setShowDetails}
                  className="w-full rounded-lg border p-3 sm:w-auto"
                >
                  <CollapsibleTrigger
                    render={
                      <Button
                        variant="ghost"
                        size="sm"
                        className="w-full justify-between"
                      />
                    }
                  >
                    Advanced details <ChevronDown className="size-4" />
                  </CollapsibleTrigger>
                  <CollapsibleContent className="pt-3 text-xs text-muted-foreground">
                    Component spacing and density are controlled through
                    semantic tokens and shared primitives.
                  </CollapsibleContent>
                </Collapsible>
              </div>
            </CardContent>
          </Card>
        </section>

        <footer className="flex flex-wrap items-center justify-between gap-2 border-t pt-5 text-xs text-muted-foreground">
          <span>Momken Terminal · UI standards</span>
          <span>shadcn/ui · Base UI · RTL ready</span>
        </footer>
      </div>
    </main>
  );
}
