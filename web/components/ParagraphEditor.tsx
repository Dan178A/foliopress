"use client";

import { EditorContent, useEditor } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";

import type { Run } from "@/lib/contract";
import { runsToTiptap, tiptapToRuns, type TiptapDoc } from "@/lib/rich-text";

interface ParagraphEditorProps {
  runs: Run[];
  onChange: (runs: Run[]) => void;
}

const extensions = [
  StarterKit.configure({
    heading: false,
    bulletList: false,
    orderedList: false,
    listItem: false,
    blockquote: false,
    codeBlock: false,
    code: false,
    horizontalRule: false,
    link: false,
    underline: false,
  }),
];

export default function ParagraphEditor({ runs, onChange }: ParagraphEditorProps) {
  const editor = useEditor({
    extensions,
    content: runsToTiptap(runs),
    immediatelyRender: false,
    editorProps: {
      attributes: {
        class: "tiptap",
        "aria-label": "Texto del párrafo",
      },
    },
    onUpdate: ({ editor: current }) => {
      onChange(tiptapToRuns(current.getJSON() as unknown as TiptapDoc));
    },
  });

  return (
    <div className="rounded-lg border border-line/80 bg-ink/40 focus-within:border-accent/70">
      <div className="flex items-center gap-1 border-b border-line/70 px-2 py-1.5">
        <ToolButton
          label="Negrita"
          active={editor?.isActive("bold") ?? false}
          disabled={!editor}
          onClick={() => editor?.chain().focus().toggleBold().run()}
        >
          <span className="font-bold">B</span>
        </ToolButton>
        <ToolButton
          label="Cursiva"
          active={editor?.isActive("italic") ?? false}
          disabled={!editor}
          onClick={() => editor?.chain().focus().toggleItalic().run()}
        >
          <span className="italic">I</span>
        </ToolButton>
        <ToolButton
          label="Tachado"
          active={editor?.isActive("strike") ?? false}
          disabled={!editor}
          onClick={() => editor?.chain().focus().toggleStrike().run()}
        >
          <span className="line-through">S</span>
        </ToolButton>
        <span className="ml-auto font-mono text-[10px] uppercase tracking-wider text-stone-500">
          Enter: párrafo · Mayús+Enter: salto
        </span>
      </div>
      <div className="px-3 py-2">
        <EditorContent editor={editor} />
      </div>
    </div>
  );
}

interface ToolButtonProps {
  label: string;
  active: boolean;
  disabled: boolean;
  onClick: () => void;
  children: React.ReactNode;
}

function ToolButton({ label, active, disabled, onClick, children }: ToolButtonProps) {
  return (
    <button
      type="button"
      title={label}
      aria-label={label}
      aria-pressed={active}
      disabled={disabled}
      onClick={onClick}
      className={`grid h-7 w-7 place-items-center rounded-md border text-xs transition ${
        active
          ? "border-accent/70 bg-accent/20 text-accent"
          : "border-line/70 bg-panel-soft/60 text-stone-400 hover:border-accent/40 hover:text-stone-200"
      } disabled:opacity-40`}
    >
      {children}
    </button>
  );
}
