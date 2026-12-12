import { fireEvent, render, screen } from '@testing-library/react';
import React from 'react';
import SQLEditor from './SQLEditor';
import { DataSource } from './datasource';
import { AthenaQuery } from './types';

jest.mock('@grafana/plugin-ui', () => ({
  SQLEditor: function SQLEditor() {
    return <textarea data-testid="sql-input" />;
  },
}));

const query = { refId: 'A', rawSQL: 'select 1' } as AthenaQuery;
const datasource = {} as DataSource;

describe('SQLEditor', () => {
  it.each([
    ['ctrlKey', { ctrlKey: true }],
    ['metaKey', { metaKey: true }],
  ])('runs the query on Enter with %s', (_, modifier) => {
    const onRunQuery = jest.fn();
    render(<SQLEditor query={query} datasource={datasource} onChange={jest.fn()} onRunQuery={onRunQuery} />);
    fireEvent.keyDown(screen.getByTestId('sql-input'), { key: 'Enter', ...modifier });
    expect(onRunQuery).toHaveBeenCalledTimes(1);
  });

  it('does not run the query on plain Enter', () => {
    const onRunQuery = jest.fn();
    render(<SQLEditor query={query} datasource={datasource} onChange={jest.fn()} onRunQuery={onRunQuery} />);
    fireEvent.keyDown(screen.getByTestId('sql-input'), { key: 'Enter' });
    expect(onRunQuery).not.toHaveBeenCalled();
  });
});
