import { describe, expect, it } from "vitest";
import { fireEvent, render, screen, within } from "@testing-library/react";
import ColumnChart from "./ColumnChart";

const series = [
  { label: "Episodes", color: "blue" },
  { label: "Movies", color: "orange" },
];
const columns = [
  { key: "mon", label: "Monday", tick: "Mon", values: [2, 1] },
  { key: "tue", label: "Tuesday", tick: "Tue", values: [0, 0] },
  { key: "wed", label: "Wednesday", tick: "Wed", values: [5, 0] },
];
const format = (v: number) => `${v} plays`;

describe("ColumnChart", () => {
  it("gives every value in a table, so nothing is only in the picture", () => {
    render(<ColumnChart title="Plays by day" series={series} columns={columns} format={format} />);
    const table = screen.getByRole("table", { name: "Plays by day" });
    const monday = within(table).getByRole("row", { name: /Monday/ });
    expect(within(monday).getByText("2 plays")).toBeInTheDocument();
    expect(within(monday).getByText("1 plays")).toBeInTheDocument();
  });

  it("shows every series for the column the arrow keys land on", () => {
    render(<ColumnChart title="Plays by day" series={series} columns={columns} format={format} />);
    const plot = screen.getByRole("group", { name: "Plays by day" });
    expect(screen.queryByRole("status")).not.toBeInTheDocument();

    fireEvent.keyDown(plot, { key: "ArrowRight" });
    expect(screen.getByRole("status")).toHaveTextContent("Monday2 playsepisodes1 playsmovies");

    fireEvent.keyDown(plot, { key: "ArrowLeft" });
    expect(screen.getByRole("status")).toHaveTextContent("Monday");
    fireEvent.keyDown(plot, { key: "ArrowRight" });
    fireEvent.keyDown(plot, { key: "ArrowRight" });
    fireEvent.keyDown(plot, { key: "ArrowRight" });
    expect(screen.getByRole("status")).toHaveTextContent("Wednesday5 plays");

    fireEvent.keyDown(plot, { key: "Escape" });
    expect(screen.queryByRole("status")).not.toBeInTheDocument();
  });
});
