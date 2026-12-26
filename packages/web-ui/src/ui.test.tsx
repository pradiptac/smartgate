import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";

import { CodeField, Dialog, FileField } from "./controls";
import { CountUp, ListState, Portrait } from "./ui";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

test("a code can be typed or pasted, with a space or without", () => {
  const { container } = render(<CodeField label="Code" />);
  const field = screen.getByLabelText<HTMLInputElement>("Code");
  fireEvent.change(field, { target: { value: "123 456" } });
  // What the form sends is the field; the boxes only show it.
  expect(field.value).toBe("123 456");
  const boxes = container.querySelector("[aria-hidden]")!;
  expect([...boxes.children].map((one) => one.textContent)).toEqual([..."123456"]);
});

test("a file field shows the name of the file", () => {
  render(<FileField label="File" name="file" />);
  expect(screen.getByText("Choose a file or drop it here")).toBeTruthy();
  const file = new File(["x"], "passport.pdf", { type: "application/pdf" });
  fireEvent.change(screen.getByLabelText("File"), { target: { files: [file] } });
  expect(screen.getByText("passport.pdf")).toBeTruthy();
});

test("a list says in one place that it loads and that it is empty", () => {
  const { rerender } = render(<ListState loading="Loading visits" />);
  expect(screen.getByRole("status").textContent).toBe("Loading visits");
  rerender(<ListState loading={false} empty="No visits yet." />);
  expect(screen.getByRole("status").textContent).toBe("No visits yet.");
});

test("a number is right at once for those who want no motion", () => {
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  const { container, rerender } = render(<CountUp value={3} />);
  expect(container.textContent).toBe("3");
  rerender(<CountUp value={12} />);
  expect(container.textContent).toBe("12");
});

test("a number that runs ends at its value", async () => {
  vi.stubGlobal("matchMedia", () => ({ matches: true }));
  const { container } = render(<CountUp value={7} />);
  await vi.waitFor(() => expect(container.textContent).not.toBe("7"));
  await vi.waitFor(() => expect(container.textContent).toBe("7"), 2000);
});

test("initials come from the names", () => {
  const { container, rerender } = render(
    <Portrait visitor={{ full_name: "Meera Devi Nair" }} className="" />,
  );
  expect(container.textContent).toBe("MN");
  rerender(<Portrait visitor={{ full_name: "Kabir" }} className="" />);
  expect(container.textContent).toBe("K");
});

test("a window can be closed with its button", () => {
  // jsdom does not open windows.
  HTMLDialogElement.prototype.showModal = function () {
    this.open = true;
  };
  HTMLDialogElement.prototype.close = function () {
    this.open = false;
  };
  const onClose = vi.fn();
  render(
    <Dialog title="Change the time" onClose={onClose}>
      Text
    </Dialog>,
  );
  fireEvent.click(screen.getByRole("button", { name: "Close this window" }));
  expect(onClose).toHaveBeenCalledOnce();
});
