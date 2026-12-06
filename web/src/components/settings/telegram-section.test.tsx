import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { db } from "@/mocks/handlers";
import { renderWithClient } from "@/test/render";
import { TelegramSection } from "./telegram-section";

const TOKEN = "123456789:AAH-telegram_bot_token_value";

describe("TelegramSection", () => {
  it("saves a bot token and chat id, then shows the connection without echoing the token", async () => {
    const { user } = renderWithClient(<TelegramSection />);
    expect(await screen.findByText(/Not connected/)).toBeInTheDocument();
    await user.type(screen.getByLabelText("Bot token"), TOKEN);
    await user.type(screen.getByLabelText("Chat id"), "51288731");
    await user.click(screen.getByRole("button", { name: /Save/ }));
    expect(await screen.findByText(/Connected to chat 51288731/)).toBeInTheDocument();
    expect(db.telegram).toEqual({ configured: true, chat_id: "51288731" });
    expect(screen.queryByDisplayValue(TOKEN)).not.toBeInTheDocument();
  });

  it("explains a rejected token", async () => {
    const { user } = renderWithClient(<TelegramSection />);
    await user.type(await screen.findByLabelText("Bot token"), "nope");
    await user.type(screen.getByLabelText("Chat id"), "51288731");
    await user.click(screen.getByRole("button", { name: /Save/ }));
    expect(await screen.findByText(/@BotFather/, { selector: "[role=alert]" })).toBeInTheDocument();
  });
});
