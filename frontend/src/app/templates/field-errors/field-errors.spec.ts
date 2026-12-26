import { TestBed } from '@angular/core/testing';
import { FormControl, ValidationErrors } from '@angular/forms';

import { FieldErrors } from './field-errors';

describe('FieldErrors', () => {
  function render(errors: ValidationErrors | null) {
    const fixture = TestBed.createComponent(FieldErrors);
    const control = new FormControl('');
    control.setErrors(errors);
    fixture.componentRef.setInput('control', control);
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  it('shows the contract hint before each server message on its own line', () => {
    const host = render({ server: ['first', 'second'], contract: 'hint' });
    expect([...host.querySelectorAll('div')].map((line) => line.textContent)).toEqual([
      'hint',
      'first',
      'second',
    ]);
  });

  it('renders no content without errors', () => {
    const host = render(null);
    expect(host.childElementCount).toBe(0);
    expect(host.textContent).toBe('');
  });
});
