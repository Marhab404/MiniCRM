"use client";

import {
  Alert,
  Button,
  Card,
  FieldError,
  Form,
  Input,
  Label,
  ListBox,
  Select,
  TextField,
} from "@heroui/react";
import { type FormEvent, useState } from "react";
import { validateDealFormValues } from "../schema";
import {
  DEAL_STAGES,
  DEAL_STAGE_META,
  type Deal,
  type DealInput,
  type DealStage,
  type SelectOption,
  isClosedStage,
} from "../types";

export interface DealFormProps {
  initialDeal?: Deal | null;
  companyOptions: ReadonlyArray<SelectOption>;
  contactOptions: ReadonlyArray<SelectOption>;
  memberOptions: ReadonlyArray<SelectOption>;
  onSubmit: (input: DealInput) => Promise<void>;
  onCancel?: () => void;
  isSubmitting: boolean;
  error: string | null;
}

function centsToInputDollars(amountCents: number | undefined): string {
  if (amountCents === undefined) {
    return "0.00";
  }
  return (amountCents / 100).toFixed(2);
}

export function DealForm({
  initialDeal = null,
  companyOptions,
  contactOptions,
  memberOptions,
  onSubmit,
  onCancel,
  isSubmitting,
  error,
}: DealFormProps) {
  const [title, setTitle] = useState(initialDeal?.title ?? "");
  const [stage, setStage] = useState<DealStage>(initialDeal?.stage ?? "NEW");
  const [amountDollars, setAmountDollars] = useState(
    centsToInputDollars(initialDeal?.amountCents),
  );
  const [expectedCloseDate, setExpectedCloseDate] = useState(
    initialDeal?.expectedCloseDate ?? "",
  );
  const [assigneeKey, setAssigneeKey] = useState(
    initialDeal?.assignedToUserId || "NONE",
  );
  const [companyKey, setCompanyKey] = useState(
    initialDeal?.companyId || "NONE",
  );
  const [contactKey, setContactKey] = useState(
    initialDeal?.contactId || "NONE",
  );
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});

  const isEditing = initialDeal !== null;
  const stageLocked = initialDeal !== null && isClosedStage(initialDeal.stage);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const validation = validateDealFormValues({
      title,
      stage,
      amountDollars,
      expectedCloseDate,
      assignedToUserId: assigneeKey === "NONE" ? "" : assigneeKey,
      companyId: companyKey === "NONE" ? "" : companyKey,
      contactId: contactKey === "NONE" ? "" : contactKey,
    });

    if (!validation.success) {
      setFieldErrors(validation.fieldErrors);
      return;
    }

    setFieldErrors({});
    try {
      await onSubmit(validation.data);
      if (!initialDeal) {
        setTitle("");
        setStage("NEW");
        setAmountDollars("0.00");
        setExpectedCloseDate("");
        setAssigneeKey("NONE");
        setCompanyKey("NONE");
        setContactKey("NONE");
      }
    } catch {
      // Parent displays submission error via the `error` prop.
    }
  }

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header>
        <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
          {isEditing ? `Edit ${initialDeal.title}` : "Add deal"}
        </h2>
        <Card.Description>
          {isEditing
            ? "Update deal value, associations, expected close date, or stage."
            : "Create a sales pipeline opportunity scoped to the active workspace."}
        </Card.Description>
      </Card.Header>

      <Card.Content>
        <Form onSubmit={handleSubmit} className="space-y-4">
          {error ? (
            <Alert status="danger">
              <Alert.Content>
                <Alert.Description>{error}</Alert.Description>
              </Alert.Content>
            </Alert>
          ) : null}

          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <TextField
              name="title"
              value={title}
              onChange={setTitle}
              isRequired
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.title)}
            >
              <Label>Deal title</Label>
              <Input placeholder="Enterprise Annual Contract" />
              {fieldErrors.title ? (
                <FieldError>{fieldErrors.title}</FieldError>
              ) : null}
            </TextField>

            <TextField
              name="amountDollars"
              value={amountDollars}
              onChange={setAmountDollars}
              isRequired
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.amountDollars)}
            >
              <Label>Deal value (USD)</Label>
              <Input placeholder="5000.00" inputMode="decimal" />
              {fieldErrors.amountDollars ? (
                <FieldError>{fieldErrors.amountDollars}</FieldError>
              ) : null}
            </TextField>

            <div className="space-y-1.5">
              <span className="block text-sm font-medium text-[var(--crm-ink)]">
                Pipeline stage
              </span>
              <Select
                aria-label="Deal pipeline stage"
                value={stage}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setStage(key as DealStage);
                  }
                }}
                isDisabled={isSubmitting || stageLocked}
              >
                <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {DEAL_STAGES.map((item) => (
                      <ListBox.Item
                        key={item}
                        id={item}
                        textValue={DEAL_STAGE_META[item].label}
                      >
                        {DEAL_STAGE_META[item].label}
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>
              {stageLocked ? (
                <p className="text-xs text-[var(--crm-ink-muted)]">
                  Closed deal stages are locked.
                </p>
              ) : null}
            </div>

            <TextField
              name="expectedCloseDate"
              value={expectedCloseDate}
              onChange={setExpectedCloseDate}
              isDisabled={isSubmitting}
              isInvalid={Boolean(fieldErrors.expectedCloseDate)}
            >
              <Label>Expected close date</Label>
              <Input type="date" />
              {fieldErrors.expectedCloseDate ? (
                <FieldError>{fieldErrors.expectedCloseDate}</FieldError>
              ) : null}
            </TextField>

            <div className="space-y-1.5">
              <span className="block text-sm font-medium text-[var(--crm-ink)]">
                Assigned member
              </span>
              <Select
                aria-label="Deal assigned member"
                value={assigneeKey}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setAssigneeKey(key);
                  }
                }}
                isDisabled={isSubmitting}
              >
                <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    <ListBox.Item key="NONE" id="NONE" textValue="Unassigned">
                      Unassigned
                    </ListBox.Item>
                    {memberOptions.map((member) => (
                      <ListBox.Item
                        key={member.id}
                        id={member.id}
                        textValue={member.label}
                      >
                        {member.label}
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>
            </div>

            <div className="space-y-1.5">
              <span className="block text-sm font-medium text-[var(--crm-ink)]">
                Company
              </span>
              <Select
                aria-label="Deal company"
                value={companyKey}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setCompanyKey(key);
                  }
                }}
                isDisabled={isSubmitting}
              >
                <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    <ListBox.Item key="NONE" id="NONE" textValue="No company">
                      No company
                    </ListBox.Item>
                    {companyOptions.map((company) => (
                      <ListBox.Item
                        key={company.id}
                        id={company.id}
                        textValue={company.label}
                      >
                        {company.label}
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>
            </div>

            <div className="space-y-1.5">
              <span className="block text-sm font-medium text-[var(--crm-ink)]">
                Contact
              </span>
              <Select
                aria-label="Deal contact"
                value={contactKey}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setContactKey(key);
                  }
                }}
                isDisabled={isSubmitting}
              >
                <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    <ListBox.Item key="NONE" id="NONE" textValue="No contact">
                      No contact
                    </ListBox.Item>
                    {contactOptions.map((contact) => (
                      <ListBox.Item
                        key={contact.id}
                        id={contact.id}
                        textValue={contact.label}
                      >
                        {contact.label}
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 pt-2">
            <Button type="submit" isDisabled={isSubmitting}>
              {isSubmitting
                ? isEditing
                  ? "Saving deal..."
                  : "Creating deal..."
                : isEditing
                  ? "Save deal"
                  : "Create deal"}
            </Button>
            {isEditing && onCancel ? (
              <Button
                type="button"
                variant="secondary"
                isDisabled={isSubmitting}
                onPress={onCancel}
              >
                Cancel edit
              </Button>
            ) : null}
          </div>
        </Form>
      </Card.Content>
    </Card>
  );
}
