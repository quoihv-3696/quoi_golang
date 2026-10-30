"use client";

import { ArrowDown, ArrowUp, Trash2 } from "lucide-react";

import { Toggle } from "@/components/service-types/form-controls";
import { FormFieldConstraints } from "@/components/service-types/form-fields-constraints";
import {
  changeRowType,
  FIELD_TYPES,
  FIELD_TYPE_LABELS,
  type FieldRow,
  type FieldType,
} from "@/components/service-types/form-fields-model";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { TableCell, TableRow } from "@/components/ui/table";

const TYPE_ITEMS = FIELD_TYPES.map((value) => ({ value, label: FIELD_TYPE_LABELS[value] }));

function CellError({ message }: { message?: string }) {
  return message ? (
    <p role="alert" className="text-destructive mt-1 text-xs whitespace-normal">
      {message}
    </p>
  ) : null;
}

type FormFieldRowProps = {
  row: FieldRow;
  index: number;
  count: number;
  // Lỗi 422 của riêng dòng này: { options: "...", key: "..." }.
  errors: Record<string, string>;
  readOnly: boolean;
  onChange: (row: FieldRow) => void;
  onMove: (delta: number) => void;
  onRemove: () => void;
};

// Một dòng của editor trường thông tin; lỗi API hiện ngay dưới ô tương ứng.
export function FormFieldRow({
  row,
  index,
  count,
  errors: err,
  readOnly,
  onChange,
  onMove,
  onRemove,
}: FormFieldRowProps) {
  const update = (patch: Partial<FieldRow>) => onChange({ ...row, ...patch });
  return (
    <TableRow key={row.uid} className="align-top">
      <TableCell>
        <Input
          aria-label={`Khóa của trường ${index + 1}`}
          value={row.key}
          disabled={readOnly}
          aria-invalid={Boolean(err.key)}
          onChange={(e) => update({ key: e.target.value })}
        />
        <CellError message={err.key} />
      </TableCell>
      <TableCell>
        <Input
          aria-label={`Nhãn của trường ${index + 1}`}
          value={row.label}
          disabled={readOnly}
          aria-invalid={Boolean(err.label)}
          onChange={(e) => update({ label: e.target.value })}
        />
        <CellError message={err.label} />
      </TableCell>
      <TableCell>
        <Select
          items={TYPE_ITEMS}
          value={row.type}
          disabled={readOnly}
          onValueChange={(value) => onChange(changeRowType(row, value as FieldType))}
        >
          <SelectTrigger
            className="w-full"
            aria-label={`Loại của trường ${index + 1}`}
            aria-invalid={Boolean(err.type)}
          >
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {TYPE_ITEMS.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <CellError message={err.type} />
      </TableCell>
      <TableCell>
        <Toggle
          aria-label={`Trường ${index + 1} bắt buộc`}
          checked={row.required}
          disabled={readOnly}
          onCheckedChange={(required) => update({ required })}
        />
      </TableCell>
      <TableCell>
        <Toggle
          kind="switch"
          aria-label={`Trường ${index + 1} đang bật`}
          checked={row.active}
          disabled={readOnly}
          onCheckedChange={(active) => update({ active })}
        />
      </TableCell>
      <TableCell>
        <FormFieldConstraints
          row={row}
          index={index}
          errors={err}
          disabled={readOnly}
          onChange={(patch) => update(patch)}
        />
      </TableCell>
      <TableCell>
        <Input
          aria-label={`Gợi ý của trường ${index + 1}`}
          value={row.help}
          disabled={readOnly}
          aria-invalid={Boolean(err.help)}
          onChange={(e) => update({ help: e.target.value })}
        />
        <CellError message={err.help} />
      </TableCell>
      {!readOnly && (
        <TableCell>
          <div className="flex gap-1">
            <Button
              type="button"
              size="icon-sm"
              variant="ghost"
              aria-label={`Chuyển trường ${index + 1} lên`}
              disabled={index === 0}
              onClick={() => onMove(-1)}
            >
              <ArrowUp />
            </Button>
            <Button
              type="button"
              size="icon-sm"
              variant="ghost"
              aria-label={`Chuyển trường ${index + 1} xuống`}
              disabled={index === count - 1}
              onClick={() => onMove(1)}
            >
              <ArrowDown />
            </Button>
            <Button
              type="button"
              size="icon-sm"
              variant="ghost"
              aria-label={`Xóa trường ${index + 1}`}
              onClick={onRemove}
            >
              <Trash2 />
            </Button>
          </div>
        </TableCell>
      )}
    </TableRow>
  );
}
