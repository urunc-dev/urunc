/* global document$:readonly */

// Returns the commands of a console block: the lines that start with a '$'
// prompt, joined with their continuation lines. The output is left out.
function consoleCommands(text) {
  const commands = [];
  let continued = false;

  text.trimEnd().split("\n").forEach((line) => {
    if (continued) {
      commands[commands.length - 1] += " " + line.trim();
    } else if (line.startsWith("$ ")) {
      commands.push(line.slice(2));
    } else {
      return;
    }

    const last = commands[commands.length - 1];
    continued = last.endsWith("\\");
    if (continued) {
      commands[commands.length - 1] = last.slice(0, -1).trimEnd();
    }
  });

  return commands.join("\n");
}

document$.subscribe(() => {
  document.querySelectorAll("div.language-console pre > code").forEach((code) => {
    const commands = consoleCommands(code.textContent);

    // The copy button prefers data-copy over the text of the block
    if (commands) {
      code.setAttribute("data-copy", commands);
    }
  });
});
