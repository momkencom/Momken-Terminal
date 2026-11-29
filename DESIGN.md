# Momken Terminal — Design System

## Product character

Momken Terminal is a focused infrastructure workspace for operators. The interface should feel precise, calm, compact and dependable. Dense operational data is grouped into clear cards and tables; destructive actions remain visually distinct; terminal surfaces use high-contrast monospace typography.

## Foundation

- Component system: shadcn/ui v4, Base UI primitives, base-nova style.
- Framework: Next.js App Router, React, TypeScript and Tailwind CSS v4.
- Icons: Lucide React.
- Direction: Arabic-first RTL with complete English LTR support. Direction follows the active locale.
- Typography: IBM Plex Sans Arabic as the primary family, with Inter and system sans fallbacks. Use monospace for hostnames, SSH commands, keys and terminal output.
- Density: compact operator UI. Controls are 32–36px; cards use 12px corners; borders and hairlines provide hierarchy instead of heavy shadows.
- Responsive behavior: desktop sidebar collapses to icons; on mobile it becomes a sheet. Tables scroll horizontally and forms become a single column.

## Color roles

Colors are semantic OKLCH tokens in src/app/globals.css; components must consume semantic tokens rather than hard-coded palette colors.

| Role | Light theme | Dark theme | Use |
|---|---|---|---|
| background / foreground | cool near-white / deep slate | deep slate / near-white | application canvas and text |
| card / card-foreground | white / deep slate | raised slate / near-white | content surfaces |
| primary / primary-foreground | Momken blue / white | soft blue / deep slate | primary actions and focus |
| secondary | pale blue-gray | muted slate | secondary controls |
| muted / muted-foreground | quiet slate | raised slate | helper copy and low emphasis |
| accent | blue-tinted neutral | blue-tinted slate | selected and hovered states |
| destructive | red | red | destructive actions and errors |
| sidebar | deep slate | near-black slate | primary navigation |

## Shape and elevation

- radius-sm: 4px — compact accents.
- radius-md: 6px — menu items and compact controls.
- radius-lg: 8px — buttons and inputs.
- radius-xl: 12px — cards, dialogs and panels.
- radius-2xl: 16px — larger grouped surfaces.
- radius-4xl: pill — status badges.
- Use hairline borders for cards. Reserve elevation for overlays, popovers and dialogs.

## Component recipes

- Navigation: SidebarProvider, Sidebar, SidebarGroup, SidebarMenu, SidebarMenuButton and SidebarInset.
- Actions: Button variants default, secondary, outline, ghost and destructive; icons use data-icon inline-start or inline-end.
- Data: Card composition, Table, Badge, Skeleton and ScrollArea.
- Forms: FieldGroup, Field, FieldLabel, FieldDescription, FieldError, Input, Select and Textarea.
- Overlays: Dialog, Sheet, DropdownMenu, Popover and Tooltip; every dialog has a title and description.
- Feedback: Sonner through the shared Toaster; use success, info, warning and error semantics.
- Terminal: keep terminal output in a dedicated monospace surface; never imply a session is live until the SSH engine confirms it.

## Accessibility and interaction

- Keep keyboard focus visible and maintain semantic HTML.
- Every icon-only button requires an accessible label and a tooltip where useful.
- Use aria-invalid and FieldError for form errors.
- Dialogs must have a title and description; focus stays within the dialog while open.
- Status must be conveyed with text and not color alone.
- Preserve RTL reading order, field alignment and overlay placement.
- Support reduced motion and avoid animation that obscures operational state.

## Do / don't

- Do use semantic tokens and shadcn component variants.
- Do use real infrastructure data or explicitly labeled empty states.
- Do use monospace for endpoints and terminal content.
- Don't invent live CPU, memory, session or connectivity metrics.
- Don't use arbitrary one-off colors, border radii or custom control primitives when a shadcn component exists.
- Don't send private keys or passwords to browser logs, telemetry or toast notifications.