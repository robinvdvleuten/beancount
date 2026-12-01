import { autocompletion, type CompletionContext } from "@codemirror/autocomplete";
import { syntaxTree } from "@codemirror/language";
import type { SyntaxNode } from "@lezer/common";
import { matchSorter } from "match-sorter";
import type { AccountInfo } from "../types";

// The directives whose first argument, after the date, is an account
const ACCOUNT_DIRECTIVES = ["Open", "Close", "Balance", "Pad", "Note", "Document"];

const ACCOUNT_CHAR = "[\\w:-]";
const ACCOUNT_BEFORE_CURSOR = new RegExp(`${ACCOUNT_CHAR}+`);
const ACCOUNT_REST = new RegExp(`^${ACCOUNT_CHAR}*$`);
// A posting whose account is still being typed: the grammar does not make a
// Posting of it yet
const PARTIAL_POSTING = new RegExp(`^\\s+(?:[*!]\\s+)?[A-Z]${ACCOUNT_CHAR}*$`);

// The nearest of node and its ancestors with one of the names.
const closest = (node: SyntaxNode | null, names: string[]): SyntaxNode | null => {
  for (; node; node = node.parent) {
    if (names.includes(node.name)) return node;
  }
  return null;
};

const isInAccountContext = (context: CompletionContext): boolean => {
  const node = syntaxTree(context.state).resolveInner(context.pos, -1);

  if (closest(node, ["String", "LineComment", "OrgHeader"])) return false;

  // A Transaction reached before a Posting is the transaction's own line,
  // with its payee and narration
  if (node.name === "Account" || closest(node, ["Posting", "Transaction"])?.name === "Posting") {
    return true;
  }

  const directive = closest(node, ACCOUNT_DIRECTIVES);
  if (directive) {
    // A directive still without its date, such as one being typed, counts too
    const date = directive.getChild("Date");
    if (!date || context.pos > date.to) return true;
  }

  const line = context.state.doc.lineAt(context.pos);
  return (
    closest(node, ["PostingBlock"]) !== null &&
    PARTIAL_POSTING.test(line.text.slice(0, context.pos - line.from))
  );
};

/** Completes account names where the ledger's syntax takes an account. */
export const accountCompletion = (accounts: AccountInfo[]) =>
  autocompletion({
    activateOnTyping: true,
    override: [
      (context) => {
        if (!isInAccountContext(context)) return null;

        const word = context.matchBefore(ACCOUNT_BEFORE_CURSOR);
        if (!word || (word.from === word.to && !context.explicit)) return null;

        return {
          from: word.from,
          options: matchSorter(accounts, word.text, {
            keys: ["name"],
            threshold: matchSorter.rankings.CONTAINS,
          }).map((account) => ({
            label: account.name,
            type: "variable",
            detail: account.type,
          })),
          validFor: ACCOUNT_REST,
        };
      },
    ],
  });
